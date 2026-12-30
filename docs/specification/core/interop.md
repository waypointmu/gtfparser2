# Interop with Lua and JavaScript

Extends PROP-50..54. The engine contains no Lua or JS: a host registers each language through a seam.

Core: `/interop [-v<var>] <lang> <code>`, `interop(lang, code)`, `interop_call(lang, "module#fn", args...)`.
`/lua`, `/js`, `lua()`, `js()` are library macros over them (`gtflib/io.tf`);
a `/lua` or `/js` command the application registers takes the place of the macro. `/calllua` keeps its meaning.

| Lua / JS value | TF value |
|---|---|
| string | string |
| number | number (integer when whole and in range) |
| boolean | 1 / 0 |
| nil, null, undefined | empty string |
| array, sequence table | list |
| object, keyed table | map |
| function, userdata, cycle | error |

The same table applies in reverse for arguments. Errors are catchable with `/try`. A promise or waiting
result is obtained with `/await`. Data passed as arguments is never treated as code. The call needs
`script.lua` / `script.js` and carries the caller's lane, grants and jail. Callbacks cross as events
(`emit`), never as function values.

## Offered macros (PROP-54)

Guest code calls a TF macro only after `/offer name...`. The offering lane needs the macro's lane or higher.

| ID | Rule | Test |
|---|---|---|
| IOP-01 | `/unoffer name...` withdraws offers. It needs the lane that offered, or higher; offering again never lowers that. A jail reaches only its own offers. | a download cannot unoffer a user's offer |
| IOP-02 | An offer belongs to one definition. `/undef`, `/purge`, `/edit` and any redefinition, identical text included, drop it; a file or macro that redefines must `/offer` again. | reload a file that offers -> still offered |
| IOP-03 | Unloading a source (`Interp.CancelSource`) drops the offers its code made and those of macros it defined. An unloaded jail's offers are gone. | cancel the file -> not offered |
| IOP-04 | A definition that was not offered is never called in place of an offered one. | lower lane shadows the name |
| IOP-05 | A guest can list the offered names it may call (`InteropContext.Offers`; `tf.offers()` in the examples). | unoffered and refused names are absent |

## Native data

Data crossing a boundary arrives as native lists and maps. JSON text appears only when asked for:
`json_encode`, `json_decode`, a host that passes JSON, or text substitution (DATA-60).

- Offered macro arguments: `{1}`, `{2}`, ... in an expression is the list or map. `%1`, `{*}`, `{-1}` and `{L}`
  are text, and so is a container the macro passes on to another macro (DATA-04). No argument is evaluated.
- Guest arguments and results, `/await` results and `event_data()` are native. `%*` in an event handler is the
  data's text.
- A Go host reads a value with `Value.Native()`, makes one with `Engine.NewValue`, and can use
  `Engine.EmitData` and `Engine.CompleteOpData` in place of the JSON forms.
- Still text: `OnVarChange`, `Engine.Var` and `SetVar`, `OpRequest.Options` and `Commands`, sort comparator
  arguments (DATA-13).
