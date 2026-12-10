// Command iqosctl reads and controls an IQOS ILUMA device attached over USB.
//
//	iqosctl status   serial, lock state, counters
//	iqosctl lock     lock and verify
//	iqosctl unlock   unlock and verify
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	iqos "github.com/DreamsAreReal/go-iqos"
	"github.com/DreamsAreReal/go-iqos/usbhid"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "status"
	if len(args) > 0 {
		cmd = args[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	t, err := usbhid.Open()
	if err != nil {
		return err
	}
	defer t.Close()
	dev := iqos.New(t)

	switch cmd {
	case "status":
	case "lock":
		if err := dev.Lock(ctx); err != nil {
			return err
		}
		fmt.Println("locked")
	case "unlock":
		if err := dev.Unlock(ctx); err != nil {
			return err
		}
		fmt.Println("unlocked")
	default:
		return fmt.Errorf("unknown command %q (want status|lock|unlock)", cmd)
	}
	return printStatus(ctx, dev)
}

func printStatus(ctx context.Context, dev *iqos.Device) error {
	serial, err := dev.Serial(ctx)
	if err != nil {
		return err
	}
	st, err := dev.LockState(ctx)
	if err != nil {
		return err
	}
	c, err := dev.Counters(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("serial:   %s\nlocked:   %v (register %x)\nsticks:   %d\nattempts: %d\nevents:   %d\n",
		serial, st.Locked, st.Raw, c.Sticks, c.Attempts, c.Events)
	return nil
}
