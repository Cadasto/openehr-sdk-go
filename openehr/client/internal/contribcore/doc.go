// Package contribcore is the class-free core the two contribution builders
// share, the EHR API's and the Demographic API's: the option state of one
// version, the checks and assembly of one change, the batch checks, the loop
// that builds the accumulated changes, and the shape checks of a submission.
//
// It names no class of either leaf. A leaf supplies what is its own through
// type parameters and closures: its class set, its write-side version
// wrapper, its batch audit and the class check of its submission.
package contribcore
