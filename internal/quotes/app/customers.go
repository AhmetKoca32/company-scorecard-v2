package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// AddCustomerInput is a request to add a customer. RequestKey is the client's idempotency key.
type AddCustomerInput struct {
	CustomerFields
	RequestKey string
}

// CustomerResult is the customer a request ended with.
type CustomerResult struct {
	Customer Customer
	Outcome  Outcome
}

// AddCustomer stores a customer card. A repeated request is recognized before its content is judged:
// otherwise the retry of a stored customer would be told that its title is taken.
func (s *Service) AddCustomer(ctx context.Context, a Actor, in AddCustomerInput) (CustomerResult, error) {
	if _, err := s.authorize(ctx, a, domain.AddCustomer); err != nil {
		return CustomerResult{}, err
	}
	if err := checkRequestKey(in.RequestKey); err != nil {
		return CustomerResult{}, err
	}
	fields := in.Normalized()
	if res, err := s.repeatedCustomer(ctx, a, in.RequestKey, fields); !errors.Is(err, ErrNoRow) {
		return res, err
	}
	if err := fields.Validate(); err != nil {
		return CustomerResult{}, err
	}
	now := s.d.Clock.Now()
	id, err := s.d.IDs.New(now)
	if err != nil {
		return CustomerResult{}, err
	}
	c := NewCustomer{Customer: Customer{ID: id, CustomerFields: fields}, TitleKey: s.d.TitleKeys.Key(fields.Title),
		RequestKey: in.RequestKey, Actor: a, At: now}
	err = s.d.Store.AddCustomer(ctx, c)
	if err == nil {
		return CustomerResult{Customer: c.Customer, Outcome: Created}, nil
	}
	if !errors.Is(err, ErrTaken) {
		return CustomerResult{}, fmt.Errorf("quotes: add customer: %w", err)
	}
	// Either the same request won the race, or the title is taken. The request comes first.
	if res, err := s.repeatedCustomer(ctx, a, in.RequestKey, fields); !errors.Is(err, ErrNoRow) {
		return res, err
	}
	existing, err := s.d.Store.CustomerByTitle(ctx, a.OrganizationID, c.TitleKey)
	if err != nil {
		return CustomerResult{}, fmt.Errorf("quotes: customer by title: %w", err)
	}
	return CustomerResult{Customer: existing, Outcome: TitleTaken}, nil
}

func (s *Service) repeatedCustomer(ctx context.Context, a Actor, key string, fields CustomerFields) (CustomerResult, error) {
	c, err := s.d.Store.CustomerByRequest(ctx, a, key)
	if err != nil {
		return CustomerResult{}, fmt.Errorf("quotes: customer by request: %w", err)
	}
	if c.Equal(fields) {
		return CustomerResult{Customer: c, Outcome: Repeated}, nil
	}
	return CustomerResult{Customer: c, Outcome: SavedEarlier}, nil
}

// Customers lists the organization's customers.
func (s *Service) Customers(ctx context.Context, a Actor) ([]Customer, error) {
	if _, err := s.authorize(ctx, a, domain.ReadCustomers); err != nil {
		return nil, err
	}
	cs, err := s.d.Store.Customers(ctx, a.OrganizationID)
	if err != nil {
		return nil, fmt.Errorf("quotes: customers: %w", err)
	}
	return cs, nil
}
