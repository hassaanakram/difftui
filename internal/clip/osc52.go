package clip

import (
	"encoding/base64"
	"fmt"
	"os"
)

// osc52MaxBytes caps what we hand to the terminal: most emulators silently
// drop very long OSC 52 payloads, and a stuck escape sequence is worse than a
// failed copy.
const osc52MaxBytes = 74994

// osc52 asks the terminal emulator to take the text, which is the only route
// that works over ssh without a local clipboard tool. Written to /dev/tty so
// it bypasses the alt-screen renderer rather than landing in the diff view.
func osc52(text string) error {
	if len(text) > osc52MaxBytes {
		return fmt.Errorf("selection too large for the terminal clipboard (%d bytes)", len(text))
	}
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer tty.Close()
	seq := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
	if os.Getenv("TMUX") != "" {
		// tmux eats unknown sequences unless they are wrapped for passthrough.
		seq = "\x1bPtmux;\x1b" + seq + "\x1b\\"
	}
	_, err = tty.WriteString(seq)
	return err
}
