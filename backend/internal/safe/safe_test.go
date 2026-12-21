package safe

import "testing"

func TestRecoverContainsPanic(t *testing.T) {
	// If Recover did not stop the panic, this test would crash instead of passing.
	func() {
		defer Recover("test")
		panic("boom")
	}()
}

func TestRecoverWithoutPanicIsNoop(t *testing.T) {
	func() {
		defer Recover("test")
	}()
}
