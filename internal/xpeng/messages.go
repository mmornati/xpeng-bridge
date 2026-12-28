package xpeng

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
)

const messagesURL = "https://msgcenter-oversea-eur.xiaopeng.com"

// categories of the message centre: vehicle, system, charging, service, orders
// and events. XPENG lists one per request.
var categories = []string{"XPMOBILE-VEH", "XPMOBILE-PUS", "XPMOBILE-CHA", "XPMOBILE-SER", "XPMOBILE-ORD", "XPMOBILE-JOY"}

// Message is one entry of the app's message centre.
type Message struct {
	ID       string
	Category string
	Time     string // as XPENG writes it: no time zone is given
	Title    string
	Text     string
}

type messageItem struct {
	ID      string `json:"id"`
	Time    string `json:"createTime"`
	Content string `json:"messageContent"` // JSON in a string, not always valid
}

func (i messageItem) message(category string) Message {
	var c struct {
		Title string `json:"title"`
		Desc  string `json:"desc"`
		Inner struct {
			Title string `json:"title"`
			Desc  string `json:"description"`
		} `json:"msgContent"`
	}
	if json.Unmarshal([]byte(i.Content), &c) != nil && c.Desc == "" && c.Inner.Desc == "" {
		c.Desc = i.Content
	}
	if c.Inner.Title != "" {
		c.Title = c.Inner.Title
	}
	if c.Inner.Desc != "" {
		c.Desc = c.Inner.Desc
	}
	at, _, _ := strings.Cut(i.Time, ".")
	return Message{ID: i.ID, Category: category, Time: at, Title: plain(c.Title), Text: plain(c.Desc)}
}

var (
	lineBreak = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|li)>`)
	tag       = regexp.MustCompile(`<[^>]+>`)
)

func plain(s string) string {
	return strings.TrimSpace(html.UnescapeString(tag.ReplaceAllString(lineBreak.ReplaceAllString(s, "\n"), "")))
}

// ListMessages reads the latest messages of every category, oldest first. It
// does not mark them as read.
func (c *Client) ListMessages() ([]Message, error) {
	if c.Messages == nil {
		return nil, errors.New("no client for the message centre")
	}
	uid := c.Session().UID
	var out []Message
	for _, category := range categories {
		body, _ := json.Marshal(map[string]any{
			"param": map[string]string{"firstClassificationCode": category}, "size": 30, "uid": uid, "page": 1,
		})
		var data json.RawMessage
		if err := c.optional(request{base: c.MessagesBase, path: "/v3/app/notification/page", body: string(body)}, &data); err != nil {
			return nil, err
		}
		if !bytes.HasPrefix(data, []byte("[")) { // an empty category is not always a list
			continue
		}
		var items []messageItem
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, fmt.Errorf("messages: %w", err)
		}
		for _, i := range items {
			out = append(out, i.message(category))
		}
	}
	slices.SortStableFunc(out, func(a, b Message) int { return strings.Compare(a.Time, b.Time) })
	return out, nil
}
