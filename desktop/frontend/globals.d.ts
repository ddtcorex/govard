// Wails generates `@enum {string}` const objects in its generated model
// modules and refers to them by name in `@type` JSDoc; TypeScript 7 no longer
// gives `@enum` a type name, so the generated models need these aliases.
type DoctorFixKind = string;
type OpStatus = string;
