// Package const4plans holds the identifiers the plans package uses to place
// a space's manually-provisioned plan record in its storage tree — mirrors
// the const4<module> packages used across the Sneat ecosystem's extension
// backends and this repo's own recordings/const4recordings.
package const4plans

// ModuleID is the extension module id a space's plan record is namespaced
// under: spaces/{spaceID}/ext/chatwright/... . Duplicated (not imported)
// from recordings/const4recordings.ModuleID so plans/ has zero dependency
// on recordings/ — see this repo's README "package layout".
const ModuleID = "chatwright"

// PlanCollection is the Firestore subcollection a space's plan record lives
// under: spaces/{spaceID}/ext/chatwright/plan/{PlanDocID}.
const PlanCollection = "plan"

// PlanDocID is the singleton document id within PlanCollection — a space
// has exactly one plan record.
const PlanDocID = "current"
