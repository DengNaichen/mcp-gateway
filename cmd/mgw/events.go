package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (c *command) events(a *action) (any, error) {
	if a.Name() == "events show" {
		if err := a.parse("<id>"); err != nil {
			return nil, err
		}
		return c.client.GetEvent(c.ctx, a.Arg(0))
	}
	if a.Name() != "events list" && a.Name() != "events follow" {
		return nil, errors.New("unknown events action (see events --help)")
	}
	var f apitypes.EventFilter
	a.StringVar(&f.Kind, "kind", "", "Event kind")
	a.StringVar(&f.Decision, "decision", "", "Decision")
	a.StringVar(&f.RepoID, "repo", "", "Repository ID")
	a.StringVar(&f.ServiceID, "service", "", "Service ID")
	a.StringVar(&f.Protocol, "protocol", "", "Protocol")
	a.StringVar(&f.ApprovalID, "approval-id", "", "Approval ID")
	a.StringVar(&f.RuleID, "rule-id", "", "Rule ID")
	a.StringVar(&f.Query, "q", "", "Search events")
	a.IntVar(&f.Limit, "limit", 100, "Maximum events per page")
	a.StringVar(&f.Before, "before", "", "History cursor")
	follow := a.Bool("follow", a.Name() == "events follow", "Stream new events until interrupted")
	interval := a.Duration("interval", 2*time.Second, "Polling interval")
	if err := a.parse(""); err != nil {
		return nil, err
	}
	if f.Limit <= 0 || *interval <= 0 {
		return nil, errors.New("--limit and --interval must be positive")
	}
	if *follow {
		if a.provided("before") {
			return nil, errors.New("--before cannot be combined with follow")
		}
		return nil, c.followEvents(f, *interval)
	}
	page, err := c.client.QueryEvents(c.ctx, f)
	if err != nil {
		return nil, err
	}
	if c.tableMode() {
		rows := make([]result, 0, len(page.Items))
		for _, e := range page.Items {
			rows = append(rows, eventRow(e))
		}
		if err := c.render(rows); err != nil {
			return nil, err
		}
		if page.HasMore {
			_, err = fmt.Fprintln(c.out, "Next cursor:", page.NextCursor)
		}
		return nil, err
	}
	return page, nil
}
func eventRow(e apitypes.Event) result {
	return result{"id": e.ID, "time": e.Time.Format(time.RFC3339), "kind": e.Kind, "title": e.Title, "status": e.Status, "repo": e.RepoID, "duration_ms": e.DurationMS}
}

func (c *command) followEvents(history apitypes.EventFilter, interval time.Duration) error {
	ctx, stop := signal.NotifyContext(c.ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := c.pollEvents(ctx, history, interval)
	if ctx.Err() != nil && c.ctx.Err() == nil && errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func (c *command) pollEvents(ctx context.Context, history apitypes.EventFilter, interval time.Duration) error {
	// Capture the commit position before reading history. A timestamp after
	// the log asks for an empty tail page with the current opaque cursor.
	// Starting after the newest displayed timestamp can lose a late commit.
	tail := history
	tail.Before = ""
	tail.After = "9999-12-31T23:59:59Z"
	head, err := c.followPage(ctx, tail, interval)
	if err != nil {
		return err
	}
	if head.NextCursor == "" {
		return errors.New("gateway did not return a follow cursor")
	}
	tail.After = head.NextCursor
	page, err := c.followPage(ctx, history, interval)
	if err != nil {
		return err
	}
	slices.Reverse(page.Items)
	overlap := make(map[string]bool, len(page.Items))
	for _, e := range page.Items {
		if err := c.streamEvent(e); err != nil {
			return err
		}
		overlap[e.ID] = true
	}
	for {
		batch, err := c.followPage(ctx, tail, interval)
		if err != nil {
			return err
		}
		for _, e := range batch.Items {
			if !overlap[e.ID] {
				if err := c.streamEvent(e); err != nil {
					return err
				}
			}
		}
		if batch.NextCursor == "" || batch.HasMore && batch.NextCursor == tail.After {
			return errors.New("gateway returned an invalid follow cursor")
		}
		tail.After = batch.NextCursor
		if batch.HasMore {
			continue
		}
		clear(overlap)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}

// Retry a transient failure at the same cursor before publishing any events.
func (c *command) followPage(ctx context.Context, filter apitypes.EventFilter, interval time.Duration) (apitypes.EventPage, error) {
	delay := min(interval, time.Second)
	for attempt := 0; ; attempt++ {
		page, err := c.client.QueryEvents(ctx, filter)
		if err == nil || ctx.Err() != nil || attempt == 3 {
			return page, err
		}
		var api *apiclient.APIError
		var network net.Error
		switch {
		case errors.As(err, &api) && (api.Status == http.StatusTooManyRequests || api.Status >= 500 && api.Status <= 504):
			delay = max(delay, api.RetryAfter)
		case errors.As(err, &network):
		default:
			return page, err
		}
		select {
		case <-ctx.Done():
			return page, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 4*time.Second)
	}
}

func (c *command) streamEvent(e apitypes.Event) error {
	if c.tableMode() {
		_, err := fmt.Fprintf(c.out, "%s  %-16s  %-12s  %-10s  %s\n", e.Time.Format(time.RFC3339), cell(e.ID), cell(e.Kind), cell(e.Status), cell(e.Title))
		return err
	}
	return json.NewEncoder(c.out).Encode(e)
}
