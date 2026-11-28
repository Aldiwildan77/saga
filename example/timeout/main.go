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

func main() {
	order := Order{ID: "order-510"}

	flow := saga.Sequence(
		saga.Do[Order, Order]("reserve-inventory", func(
			ctx context.Context, order Order,
		) (Order, error) {
			fmt.Println("reserve inventory")
			return order, nil
		}).Compensate(saga.SequentialCompensations[Order](
			func(context.Context, Order) (any, error) {
				fmt.Println("release inventory")
				return nil, nil
			},
		)),

		saga.Do[Order, Order]("charge-payment", func(
			ctx context.Context, order Order,
		) (Order, error) {
			fmt.Println("charge payment: waiting for gateway")

			select {
			case <-time.After(time.Second):
				return order, nil
			case <-ctx.Done():
				return order, ctx.Err()
			}
		}).Timeout(100*time.Millisecond),
	)

	err := saga.Run(context.Background(), flow, order)
	if errors.Is(err, context.DeadlineExceeded) {
		log.Printf("saga timed out: %v", err)
	}
}
