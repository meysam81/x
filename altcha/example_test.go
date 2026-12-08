package altcha_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	lib "github.com/altcha-org/altcha-lib-go/v2"

	"github.com/meysam81/x/altcha"
)

func Example_memoryStore() {
	ctx := context.Background()

	// A random key suits one process, and pairs with the in-memory store,
	// which forgets on restart.
	key, err := altcha.RandomKey()
	if err != nil {
		fmt.Println(err)
		return
	}
	svc, err := altcha.New(altcha.Config{HMACKey: key, Cost: 1}, altcha.NewMemoryStore())
	if err != nil {
		fmt.Println(err)
		return
	}

	// The widget does this part in the browser.
	challenge, err := svc.NewChallenge()
	if err != nil {
		fmt.Println(err)
		return
	}
	solution, err := lib.SolveChallenge(lib.SolveChallengeOptions{
		Challenge: challenge,
		DeriveKey: lib.DeriveKeyPBKDF2(),
		Timeout:   time.Minute,
	})
	if err != nil || solution == nil {
		fmt.Println("unsolved", err)
		return
	}
	raw, err := json.Marshal(lib.Payload{Challenge: challenge, Solution: *solution})
	if err != nil {
		fmt.Println(err)
		return
	}
	payload := base64.StdEncoding.EncodeToString(raw)

	if err := svc.Verify(ctx, payload); err == nil {
		fmt.Println("spent once")
	}
	if err := svc.Verify(ctx, payload); errors.Is(err, altcha.ErrReplayed) {
		fmt.Println("replayed")
	}
	// Output:
	// spent once
	// replayed
}
