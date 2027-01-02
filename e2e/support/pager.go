package main

import "github.com/bilus/bennu"

// pager is a view whose links change the path and the query of its URL.
type pager struct {
	Book  string
	Page  string
	Count int
}

func pagerFactory() (*pager, error) { return &pager{Book: "", Page: "", Count: 0}, nil }

// OnParams reads the book from the path and the page from the query.
func (p *pager) OnParams(_ bennu.Ctx, params bennu.Params) error {
	p.Book = params.PathValue("book")
	p.Page = params.URL.Query().Get("page")
	return nil
}

func (p *pager) Inc(bennu.Ctx) { p.Count++ }
