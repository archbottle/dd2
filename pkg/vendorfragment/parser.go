package vendorfragment

import "github.com/archbottle/dd2/pkg/common"

// Parser parses a single user agent for vendor fragment information.
// Created via ParserFactory.NewParser() - do not instantiate directly.
type Parser struct {
	factory      *ParserFactory
	userAgent    string
	matchedRegex string
}

// Option is a functional option for configuring Parser behavior.
type Option func(*Parser)

// Parse matches the UA against vendor fragments and returns the detected brand.
// Mirrors PHP: VendorFragment::parse(): ?array returning ['brand' => $brand]
func (p *Parser) Parse() map[string]string {
	return p.ParseWithScan(nil)
}
func (p *Parser) ParseWithScan(scan *common.Scan) map[string]string {
	p.matchedRegex = ""

	if p.factory == nil || p.userAgent == "" {
		return nil
	}

	for _, rule := range p.factory.index.FileCandidates(p.userAgent, scan) {
		if re := p.factory.compiled[rule.raw]; re != nil {
			if ok, err := re.MatchString(p.userAgent); err == nil && ok {
				p.matchedRegex = rule.raw
				return map[string]string{"brand": rule.brand}
			}
		}
	}
	return nil
}

// MatchedRegex returns the fragment (regex) that matched during the last Parse().
// Mirrors PHP: VendorFragment::getMatchedRegex(): ?string
func (p *Parser) MatchedRegex() string {
	return p.matchedRegex
}
