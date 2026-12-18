package core

import (
	_ "embed"
	"encoding/json"
)

// AI defaults live only in generated rules. Never merge them into saved drafts.
//
//go:embed ai_sites.json
var catalogJSON []byte

type aiCompany struct {
	Company, Platform string
	Direct            bool
	Domains           []string
}

var aiCompanies = func() []aiCompany {
	var c []aiCompany
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		panic(err)
	}
	return c
}()

func aiDomains(direct bool) []string {
	seen := map[string]bool{}
	var domains []string
	for _, c := range aiCompanies {
		if c.Direct != direct {
			continue
		}
		for _, host := range c.Domains {
			if !seen[host] {
				domains = append(domains, host)
				seen[host] = true
			}
		}
	}
	return domains
}

func aiDNS(policy Map, r *RoutePolicy, local string, trusted []string) {
	for _, c := range aiCompanies {
		for _, host := range c.Domains {
			// A more specific built-in must not shadow a user-supplied parent.
			if r != nil && (matchesSuffix(host, r.DirectSites...) || matchesSuffix(host, r.ProxySites...)) {
				continue
			}
			if c.Direct {
				policy["+."+host] = []string{local}
			} else {
				policy["+."+host] = trusted
			}
		}
	}
}
