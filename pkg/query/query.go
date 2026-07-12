package query

import (
	"strconv"
	"strings"
	"time"
)

type Params struct {
	Page      int64
	Limit     int64
	Search    string
	SortBy    string
	SortOrder int
	Status    string
	From      *time.Time
	To        *time.Time
	Filters   map[string]string
}

type Source interface {
	Query(string) string
}

func Parse(source Source) Params {
	page := parseInt(source.Query("page"), 1)
	limit := parseInt(source.Query("limit"), 20)
	if limit > 100 {
		limit = 100
	}
	sortOrder := 1
	if strings.EqualFold(source.Query("sortOrder"), "desc") || source.Query("sort") == "-1" {
		sortOrder = -1
	}
	return Params{
		Page:      page,
		Limit:     limit,
		Search:    strings.TrimSpace(source.Query("search")),
		SortBy:    defaultString(source.Query("sortBy"), "createdAt"),
		SortOrder: sortOrder,
		Status:    strings.TrimSpace(source.Query("status")),
		From:      parseDate(source.Query("from")),
		To:        parseDate(source.Query("to")),
		Filters:   map[string]string{},
	}
}

func (p Params) Skip() int64 {
	if p.Page <= 1 {
		return 0
	}
	return (p.Page - 1) * p.Limit
}

func parseInt(value string, fallback int64) int64 {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}

func parseDate(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return nil
	}
	return &parsed
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
