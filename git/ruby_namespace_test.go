package git

import (
	"reflect"
	"testing"
)

func TestRubyQualifiedNames(t *testing.T) {
	above := []string{
		"module Admin",
		"  class Other",
		"  end",
		"",
		"  class RecallExternalHostedMeeting < ApplicationRecord",
	}
	got := RubyQualifiedNames("Validators", "    include ", above, "    include Validators")
	want := []string{"Admin::RecallExternalHostedMeeting::Validators", "Admin::Validators"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unqualified = %q, want %q", got, want)
	}

	got = RubyQualifiedNames("MeetingUrl", "  url = RecallExternalHostedMeeting::", []string{"class Job"}, "  url = RecallExternalHostedMeeting::MeetingUrl.parse(x)")
	want = []string{"Job::RecallExternalHostedMeeting::MeetingUrl", "RecallExternalHostedMeeting::MeetingUrl"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("qualified = %q, want %q", got, want)
	}

	// The class its own line opens is not one it is written in
	got = RubyQualifiedNames("Base", "class Foo < ", nil, "class Foo < Base")
	if len(got) != 0 {
		t.Errorf("at the top level = %q, want none", got)
	}
}

func TestPreferRubyQualified(t *testing.T) {
	defs := []Location{
		{Path: "app/models/concerns/article/validators.rb", Line: 1, Text: "module Article::Validators"},
		{Path: "app/models/concerns/recall_external_hosted_meeting/validators.rb", Line: 1, Text: "module RecallExternalHostedMeeting::Validators"},
		{Path: "app/models/candidate/validators.rb", Line: 2, Text: "  module Validators"},
	}
	got := PreferRubyQualified(defs, []string{"Admin::RecallExternalHostedMeeting::Validators", "RecallExternalHostedMeeting::Validators"})
	if len(got) != 1 || got[0].Path != defs[1].Path {
		t.Errorf("PreferRubyQualified() = %+v, want the one of RecallExternalHostedMeeting", got)
	}
	// Defined inside module Candidate: its file tells
	got = PreferRubyQualified(defs, []string{"Candidate::Validators"})
	if len(got) != 1 || got[0].Path != defs[2].Path {
		t.Errorf("PreferRubyQualified() = %+v, want the one in candidate/validators.rb", got)
	}
	// Article::Validators is not Meeting::Article::Validators' namesake
	if got := PreferRubyQualified(defs, []string{"Nope::Validators"}); len(got) != 3 {
		t.Errorf("PreferRubyQualified() with no match = %+v, want them all", got)
	}
	if rubyUnderscore("Foo::HTMLParser2::BarBaz") != "foo/html_parser2/bar_baz" {
		t.Errorf("rubyUnderscore() = %q", rubyUnderscore("Foo::HTMLParser2::BarBaz"))
	}
}
