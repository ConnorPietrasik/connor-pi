package ai

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// retryAfterDates are the forms of one instant that reach Date.parse. provider-retry.ts:58-60 reads the header with Number.parseFloat or Number first and call Date.parse only when that gives
// NaN, so a value that starts with a digit never gets there: an ISO 8601 date is its leading year in seconds (see
// TestRetryAfterISODateIsItsLeadingYear). What does get there is every date V8 reads that starts with a letter, not only the HTTP-date
// forms. V8 reads a form that names no zone (asctime, "January 2, 2006 15:04:05") in local time, which http.ParseTime reads as UTC.
func retryAfterDates(at time.Time) map[string]string {
	at = at.Truncate(time.Second)
	utc, local := at.UTC(), at.Local()
	return map[string]string{
		"IMF-fixdate":              utc.Format(http.TimeFormat),
		"RFC 850":                  utc.Format("Monday, 02-Jan-06 15:04:05 GMT"),
		"asctime in local time":    local.Format("Mon Jan _2 15:04:05 2006"),
		"month name with GMT":      utc.Format("January 2, 2006 15:04:05 GMT"),
		"month name in local time": local.Format("January 2, 2006 15:04:05"),
		"month name with offset":   at.In(time.FixedZone("", 5*3600+1800)).Format("Jan 2 2006 15:04:05 -0700"),
		"lower case IMF-fixdate":   strings.ToLower(utc.Format(http.TimeFormat)),
	}
}

func TestProviderRetryDelayAcceptsEveryDateParseForm(t *testing.T) {
	resetProviderRetry(t)
	providerRetryJitter = func() float64 { return 0 }
	for name, value := range retryAfterDates(time.Now().Add(30 * time.Second)) {
		t.Run(name, func(t *testing.T) {
			got, err := providerRetryDelay(hdr("retry-after", value), 0, 60000, "503")
			if err != nil || got < 28*time.Second || got > 30*time.Second {
				t.Fatalf("retry-after %q: delay = %v, err = %v; want about 30s", value, got, err)
			}
		})
	}
	// provider-retry.ts:61-62,65: a date Date.parse rejects is NaN, which is not finite, so the delay is the exponential backoff.
	for _, value := range []string{"tomorrow", "Thu, 32 Jan 2026 00:00:00 GMT", "January 2026 10:99", "Thu, 01 Jan 2026 25:00:00 GMT"} {
		got, err := providerRetryDelay(hdr("retry-after", value), 2, 60000, "503")
		if err != nil || got != 2*time.Second {
			t.Fatalf("retry-after %q: delay = %v, err = %v; want exponential 2s", value, got, err)
		}
	}
}

// Number.parseFloat reads the leading number of an ISO 8601 date, so provider-retry.ts:58 retries after that
// many seconds and never reaches Date.parse; this is Pi's behavior for the form, not a missing date parser.
func TestRetryAfterISODateIsItsLeadingYear(t *testing.T) {
	resetProviderRetry(t)
	got, err := providerRetryDelay(hdr("retry-after", "2026-10-01T00:00:00Z"), 0, 0, "503")
	if err != nil || got != 2026*time.Second {
		t.Fatalf("delay = %v, err = %v; want 2026s", got, err)
	}
}
