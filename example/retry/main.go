package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Aldiwildan77/saga"
)

type Order struct {
	ID string
}

var (
	errGatewayBusy  = errors.New("gateway busy")
	errCardDeclined = errors.New("card declined")
)

func main() {
	order := Order{ID: "order-620"}
	attempts := 0

	flow := saga.Sequence(
		saga.Do[Order, Order]("charge-payment", func(
			ctx context.Context, order Order,
		) (Order, error) {
			attempts++
			fmt.Println("charge payment: attempt", attempts)

			if attempts < 3 {
				return order, errGatewayBusy
			}

			return order, nil
		}).Retry(saga.RetryPolicy{
			MaxAttempts: 4,
			Backoff:     saga.ExponentialBackoff,
			Delay:       50 * time.Millisecond,
			MaxDelay:    time.Second,
			Jitter:      true,
			// A declined card fails the same way every time, so do not retry it.
			RetryIf: func(err error) bool {
				return !errors.Is(err, errCardDeclined)
			},
		}),

		saga.Do[Order, Order]("create-shipment", func(
			ctx context.Context, order Order,
		) (Order, error) {
			fmt.Println("create shipment")
			return order, nil
		}),
	)

	if err := saga.Run(context.Background(), flow, order); err != nil {
		log.Fatalf("saga failed: %v", err)
	}

	fmt.Println("order completed:", order.ID)
}
