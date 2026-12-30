package lang

import "testing"

// A host that says nothing has a keyboard; KEYBOARD fires on a change only.
func TestKeyboardPlatform(t *testing.T) {
	in, h := newTest(nil)
	in.Type("/def -h'KEYBOARD *' k = /echo keyboard %*")
	in.SetPlatform(Platform{Kind: "mobile"})
	in.Run("/echo %gtf_keyboard")
	wantOut(t, h, "1")
	in.SetPlatform(Platform{Kind: "mobile", NoKeyboard: true})
	in.SetPlatform(Platform{Kind: "mobile", NoKeyboard: true})
	in.Run("/echo %gtf_keyboard")
	wantOut(t, h, "keyboard detached\n0")
	in.SetPlatform(Platform{Kind: "mobile"})
	wantOut(t, h, "keyboard attached")
}
