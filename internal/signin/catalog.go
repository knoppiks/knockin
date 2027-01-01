package signin

import (
	"fmt"
	"math"
	"time"
)

// catalog holds all text of the pages, so that a second language needs no change to them.
type catalog struct {
	language string
	title    string

	yourAddress    string
	everyDevice    string
	checkNetwork   string
	signIn         string
	signInAgain    string
	alwaysAccess   string
	accessFor      func(time.Duration) string
	continueToPage string
	startAgain     string

	unknownAddress string
	hiddenAddress  string
	notPublic      string

	manage          string
	manageSignIn    string
	signInToManage  string
	signedInAs      func(name string) string
	noAdmissions    string
	currentAddress  string
	since           func(time.Duration) string
	lasts           func(time.Duration) string
	revoke          string
	revoked         func(prefix string) string
	stillAccess     string
	notFound        string
	revokedNotSaved string
	notification    func(name, prefix string, d time.Duration) string

	expired     string
	otherSite   string
	denied      string
	unavailable string
	notInGroup  string
	notSaved    string
}

var english = catalog{
	language: "en",
	title:    "Access for your home",

	yourAddress:    "Your address",
	everyDevice:    "After you sign in, all devices that use this address get access. This includes TVs and apps.",
	checkNetwork:   "Do this only in your home network, not on a mobile network, in a hotel or in a café.",
	signIn:         "Sign in and give access",
	signInAgain:    "Sign in again",
	alwaysAccess:   "This address always has access.",
	accessFor:      func(d time.Duration) string { return "This address has access for " + about(d) + "." },
	continueToPage: "Continue",
	startAgain:     "Start again",

	unknownAddress: "knockin cannot see your address. Tell the operator to check the settings of the proxy.",
	hiddenAddress:  "knockin sees the address of the proxy, not yours. Tell the operator to check the settings of the proxy.",
	notPublic: "This address is not a public address of a home, so knockin cannot give it access. " +
		"Tell the operator if you see this message in your home network.",

	manage:          "See or revoke the access that you gave",
	manageSignIn:    "Sign in to see and revoke the access that you gave. This does not give access to your current address.",
	signInToManage:  "Sign in",
	signedInAs:      func(name string) string { return "Signed in as " + name + "." },
	noAdmissions:    "You have given access to no address.",
	currentAddress:  "Your current address",
	since:           func(d time.Duration) string { return "Signed in " + about(d) + " ago" },
	lasts:           func(d time.Duration) string { return "Has access for " + about(d) },
	revoke:          "Revoke",
	revoked:         func(prefix string) string { return "You revoked the access of " + prefix + "." },
	stillAccess:     "This address still has access, through another member or the settings of the operator.",
	notFound:        "This access does not exist. It ended, or you revoked it before.",
	revokedNotSaved: "The access ended, but knockin could not save this. It can come back after a restart. Tell the operator.",
	notification: func(name, prefix string, d time.Duration) string {
		return name + " gave access to " + prefix + " for " + about(d) + "."
	},

	expired:     "This sign-in is too old, or it started in a different browser or tab.",
	otherSite:   "This request did not come from the page of knockin.",
	denied:      "The provider did not complete the sign-in.",
	unavailable: "The sign-in failed. Try again later, or tell the operator.",
	notInGroup:  "Your account cannot give access. Ask the operator to change this.",
	notSaved:    "knockin could not save the access. Try again later, or tell the operator.",
}

const day = 24 * time.Hour

// about rounds to one unit, because the server does not know the time zone of the member.
func about(d time.Duration) string {
	switch {
	case d >= 2*day-time.Hour:
		return count(d, day, "day")
	case d >= 2*time.Hour-time.Minute:
		return count(d, time.Hour, "hour")
	default:
		return count(max(d, time.Minute), time.Minute, "minute")
	}
}

func count(d, unit time.Duration, name string) string {
	n := int(math.Round(float64(d) / float64(unit)))
	if n == 1 {
		return "about 1 " + name
	}
	return fmt.Sprintf("about %d %ss", n, name)
}
