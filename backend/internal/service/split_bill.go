package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/datatypes"
)

// maxSplitPeople bounds how many IOUs one split can create.
const maxSplitPeople = 20

var (
	ErrSplitTooSmall = errors.New("amount is too small to split between that many people")
	ErrSplitAmounts  = errors.New("the amounts must add up to less than the bill, with each person listed once")
	ErrTooManyPeople = errors.New("a bill can be split with at most 20 people")
)

// splitShares works out what everyone pays. People with an amount pay that; the rest of the bill
// is divided equally between the user and the others. Equal shares are whole units of the currency
// (whole dollars at 0 decimals), and the user's own share takes what is left over, so the parts
// always add up to the total. shares has the same order as people.
func splitShares(total float64, people []dto.SplitPerson, decimals int) (own money.Cents, shares []money.Cents, err error) {
	rest := money.FromFloat(total)
	equalShares := money.Cents(1) // the user's
	shares = make([]money.Cents, len(people))
	for i, person := range people {
		if person.Amount == nil {
			equalShares++
			continue
		}
		shares[i] = money.FromFloat(*person.Amount)
		if shares[i] <= 0 {
			return 0, nil, ErrSplitAmounts
		}
		rest -= shares[i]
		if rest <= 0 {
			return 0, nil, ErrSplitAmounts
		}
	}

	unit := money.Cents(1)
	for d := decimals; d < 2; d++ {
		unit *= 10
	}
	each := rest / equalShares / unit * unit
	if each <= 0 && equalShares > 1 {
		return 0, nil, ErrSplitTooSmall
	}
	own = rest
	for i, person := range people {
		if person.Amount == nil {
			shares[i] = each
			own -= each
		}
	}
	return own, shares, nil
}

// SplitBill splits a bill in the ledger that is open in the app.
func (s *DebtService) SplitBill(ctx context.Context, userID uuid.UUID, req dto.SplitBillRequest) (*dto.SplitBillResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.SplitBillFor(ctx, user, req)
}

// SplitBillFor records a bill the user paid for a group: their own share becomes an expense, and
// every other person gets an IOU for theirs. It uses the user's active ledger (the LINE ledger
// for the LINE view).
func (s *DebtService) SplitBillFor(ctx context.Context, user *model.User, req dto.SplitBillRequest) (*dto.SplitBillResponse, error) {
	people, err := uniquePeople(req.People)
	if err != nil {
		return nil, err
	}
	if len(people) == 0 {
		return nil, ErrInvalidCounterparty
	}
	if len(people) > maxSplitPeople {
		return nil, ErrTooManyPeople
	}
	if money.FromFloat(req.Total) <= 0 {
		return nil, ErrInvalidDebtAmount
	}
	own, shares, err := splitShares(req.Total, people, user.CurrencyDecimals())
	if err != nil {
		return nil, err
	}
	category, err := s.splitCategory(ctx, user.ID, req.CategoryID)
	if err != nil {
		return nil, err
	}

	debts := make([]model.Debt, 0, len(people))
	for i, person := range people {
		fields, err := s.parseDebtFields(ctx, user.ID, model.DebtDirectionLent, person.Name, shares[i].Float64(), req.Date, "", req.Note)
		if err != nil {
			return nil, err
		}
		debts = append(debts, model.Debt{
			UserID:          user.ID,
			LedgerID:        user.LedgerID(),
			Direction:       fields.Direction,
			Counterparty:    fields.Counterparty,
			CounterpartyKey: fields.CounterpartyKey,
			Amount:          fields.Amount,
			Date:            fields.Date,
			Note:            fields.Note,
			Status:          model.DebtStatusOpen,
		})
	}

	expense := newSplitExpense(user, category, own, debts[0].Date, debts[0].Note, people)
	// A category the app guessed, or had to fall back to, can still be reviewed. Without a note
	// there is only a list of people, and nothing to learn from.
	expense.Reviewed = debts[0].Note == "" || (req.CategoryID != nil && !req.GuessedCategory)

	if err := s.repo.CreateSplit(ctx, expense, debts); err != nil {
		return nil, err
	}
	if s.searchSvc != nil {
		s.searchSvc.IndexTransactionAsync(expense)
	}

	resp := &dto.SplitBillResponse{
		TransactionID: expense.ID,
		Total:         money.Round2(req.Total),
		YourShare:     expense.Amount,
		Debts:         make([]dto.DebtItem, 0, len(debts)),
		Expense:       expense,
	}
	for _, d := range debts {
		resp.Debts = append(resp.Debts, toDebtItem(d))
	}
	return resp, nil
}

// UndoSplit deletes a split again: the expense and its IOUs.
func (s *DebtService) UndoSplit(ctx context.Context, userID, expenseID uuid.UUID) error {
	if err := s.repo.DeleteSplit(ctx, userID, expenseID); err != nil {
		return err
	}
	if s.searchSvc != nil {
		s.searchSvc.DeleteTransactionAsync(expenseID)
	}
	return nil
}

func newSplitExpense(user *model.User, category *model.Category, own money.Cents, date time.Time, note string, people []dto.SplitPerson) *model.Transaction {
	if note == "" {
		names := make([]string, 0, len(people))
		for _, person := range people {
			names = append(names, person.Name)
		}
		note = textutil.TruncateRunes("Split: "+strings.Join(names, ", "), 500, true)
	}
	expense := &model.Transaction{
		UserID:   user.ID,
		LedgerID: user.LedgerID(),
		Type:     model.TypeExpense,
		Category: category,
		Amount:   own.Float64(),
		Date:     &date,
		Note:     note,
		Tags:     datatypes.JSON(textutil.EncodeTagsJSON(textutil.ExtractHashtags(note))),
		Step:     model.StepCompleteQuick,
	}
	if category != nil {
		expense.CategoryID = &category.ID
	}
	return expense
}

// splitCategory returns the chosen expense category, or "other expense" when none was chosen.
// Only categories the user can use are accepted.
func (s *DebtService) splitCategory(ctx context.Context, userID uuid.UUID, categoryID *uuid.UUID) (*model.Category, error) {
	if categoryID == nil {
		return s.writeOffCategory(ctx, userID), nil
	}
	if s.catLister == nil {
		return nil, ErrInvalidCategoryType
	}
	expenseType := model.TypeExpense
	categories, err := s.catLister.ListCategoriesForUser(ctx, userID, &expenseType)
	if err != nil {
		return nil, err
	}
	for i := range categories {
		if categories[i].ID == *categoryID {
			return &categories[i], nil
		}
	}
	return nil, ErrInvalidCategoryType
}

// uniquePeople cleans the names and drops empty and repeated ones. A repeated name with an amount
// is an error, as dropping it would lose money.
func uniquePeople(people []dto.SplitPerson) ([]dto.SplitPerson, error) {
	seen := make(map[string]*float64, len(people))
	unique := make([]dto.SplitPerson, 0, len(people))
	for _, person := range people {
		display, key := normalizeCounterparty(person.Name)
		if key == "" {
			continue
		}
		if earlier, repeated := seen[key]; repeated {
			if earlier != nil || person.Amount != nil {
				return nil, ErrSplitAmounts
			}
			continue
		}
		seen[key] = person.Amount
		unique = append(unique, dto.SplitPerson{Name: display, Amount: person.Amount})
	}
	return unique, nil
}
