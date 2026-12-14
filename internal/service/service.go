// Package service holds AriDeck's use cases, such as "create a conference
// and call these phones" or "list phones with live state". HTTP handlers
// call service; service calls ari and state. Nothing calls upward.
//
// v0.1 work: conferences.go (Create, List, AddParticipant, Remove, End),
// phones.go (List), sounds.go (List with lang and format filters).
package service
