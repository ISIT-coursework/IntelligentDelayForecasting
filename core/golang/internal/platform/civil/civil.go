package civil

import "time"

type Date struct {
	year  int
	month time.Month
	day   int
}

func From(t time.Time) Date        { y, m, d := t.Date(); return Date{y, m, d} }
func Parse(s string) (Date, error) { t, e := time.Parse(time.DateOnly, s); return From(t), e }
func (d Date) Time(zone *time.Location) time.Time {
	return time.Date(d.year, d.month, d.day, 0, 0, 0, 0, zone)
}
func (d Date) String() string     { return d.Time(time.UTC).Format(time.DateOnly) }
func (d Date) Compare(b Date) int { return d.Time(time.UTC).Compare(b.Time(time.UTC)) }
