// Package const4recordings holds the identifiers the recordings package uses
// to place a saved recording in a space's storage tree — mirrors the
// const4<module> packages used across the Sneat ecosystem's extension
// backends (e.g. github.com/sneat-co/renewon/backend/renewon/const4renewon).
package const4recordings

// ModuleID is the extension module id recordings are namespaced under in a
// space's storage tree: spaces/{spaceID}/ext/chatwright/... . It is also the
// Chatwright extension id the sneat-go host registers.
const ModuleID = "chatwright"

// RecordingsCollection is the Firestore subcollection recordings are stored
// under: spaces/{spaceID}/ext/chatwright/recordings/{recordingID}.
const RecordingsCollection = "recordings"
