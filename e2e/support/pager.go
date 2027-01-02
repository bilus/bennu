package main

import "github.com/bilus/bennu"

// pager is a view whose links change the query of its URL.
type pager struct {
	Page  string
	Count int
}

func pagerFactory() (*pager, error) { return &pager{Page: "", Count: 0}, nil }

// OnParams reads the page from the query, so a patch shows it without a new start.
func (p *pager) OnParams(_ bennu.Ctx, params bennu.Params) error {
	p.Page = params.URL.Query().Get("page")
	return nil
}

func (p *pager) Inc(bennu.Ctx) { p.Count++ }
