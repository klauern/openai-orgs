package cmd

import (
	"fmt"
	"strings"
)

type usagePage[B any] = struct {
	Object   string `json:"object"`
	Data     []B    `json:"data"`
	HasMore  bool   `json:"has_more"`
	NextPage string `json:"next_page"`
}

func paginateUsage[B any, R ~usagePage[B]](
	params map[string]string,
	paginate bool,
	fetch func(map[string]string) (*R, error),
) (*R, error) {
	if !paginate {
		return fetch(params)
	}

	var buckets []B
	seen := make(map[string]struct{})
	if cursor := params["page"]; strings.TrimSpace(cursor) != "" {
		seen[cursor] = struct{}{}
	}

	for {
		response, err := fetch(params)
		if err != nil {
			return nil, err
		}
		current := usagePage[B](*response)
		buckets = append(buckets, current.Data...)
		if !current.HasMore {
			return new(R(usagePage[B]{Object: "page", Data: buckets})), nil
		}
		if strings.TrimSpace(current.NextPage) == "" {
			return nil, fmt.Errorf("usage response has_more without a non-blank next_page cursor")
		}
		if _, exists := seen[current.NextPage]; exists {
			return nil, fmt.Errorf("usage pagination cursor repeated")
		}
		seen[current.NextPage] = struct{}{}
		params["page"] = current.NextPage
	}
}
