package export

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrNoData is returned when the database has nothing for that period.
var ErrNoData = errors.New("nothing in the database for this period")

// Download gives the history between two times as CSV: time (UTC), quantity, where
// it comes from, and value. The rows are grouped by quantity. The caller closes it.
//
// Everything passes through without being kept: a month is well over a million rows.
func Download(ctx context.Context, base string, from, to time.Time) (io.ReadCloser, error) {
	q := url.Values{
		"match[]": {`{__name__=~"` + carMetric + `|` + cloudMetric + `"}`},
		"format":  {"__timestamp__:rfc3339,param,__name__,source,__value__"},
		"start":   {strconv.FormatInt(from.Unix(), 10)}, "end": {strconv.FormatInt(to.Unix(), 10)},
	}
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/api/v1/export/csv?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the database: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("the database answered %s", resp.Status)
	}
	rows := bufio.NewReader(resp.Body)
	if head, _ := rows.Peek(len("__timestamp__")); string(head) == "__timestamp__" { // its own names, in recent versions
		if _, err := rows.ReadString('\n'); err != nil && err != io.EOF {
			resp.Body.Close()
			return nil, err
		}
	}
	if _, err := rows.Peek(1); err != nil {
		resp.Body.Close()
		if err == io.EOF {
			err = ErrNoData
		}
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(strings.NewReader("time,quantity,series,source,value\n"), rows), resp.Body}, nil
}
