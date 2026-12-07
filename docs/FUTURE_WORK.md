# Future Work & Planned Improvements

Ideas and enhancements queued for future iterations:

## 1. Smart Merchant-to-Category Learning *(Low effort, high daily UX win)*
- Store per-user merchant rules whenever the user recategorizes a scanned receipt, LIFF receipt upload, or imported 載具 CSV entry (e.g., `統一超商 → Food`, `台灣電力 → Bills`), plus exact `tax:<8-digit 統編>` matching for Taiwan e-Invoice QR codes.
- **Two-level priority for multi-purpose stores** (such as 7-Eleven / FamilyMart / PX Mart):
  1. **Item-level keyword match first** when item details are available (e.g., `拿鐵咖啡 → Food`, `USB 3.1 → Shopping`).
  2. **Learned merchant default** when item details are missing or ambiguous.
  3. **Built-in fuzzy matcher / `other expense` fallback**.
- Include an **Auto-Category Rules** management card in Settings so users can inspect, add, or delete rules anytime.

## 2. Taiwan Carrier Barcode (手機條碼) Widget *(Low effort)*
- Allow TWD users to save their `/XXXXXXX` carrier barcode and render a scannable **Code 39 SVG** directly on the Dashboard / Invoices view.
- Once MOF API credentials (`appID`) are approved, add automatic 載具 invoice syncing alongside the existing CSV import.

## 3. Tags & Bulk Edit in LIFF *(Medium effort)*
- Support free-form `#tags` (e.g., `#tokyo-trip`, `#reimbursable`) for cross-category filtering and exports.
- Add multi-select bulk recategorize and bulk delete on the Dashboard.
