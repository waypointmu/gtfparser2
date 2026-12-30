# Number functions

Built in. Integers are 64-bit; a result too large becomes a real number. Real numbers print with a
decimal point. Arithmetic operators are in the [guide](../../guides/tfscripting.md#operators);
note that `/` between integers drops the remainder.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="abs"></a>`abs(x)` | absolute value | `abs(-3)` | `3` |
| <a id="mod"></a>`mod(a,b)` | remainder, with the sign of `a`; `b` = 0 is an error | `mod(-7,3)` | `-1` |
| <a id="trunc"></a>`trunc(x)` | drop the fraction | `trunc(-1.9)` | `-1` |
| <a id="sqrt"></a>`sqrt(x)` | square root | `sqrt(16)` | `4.` |
| <a id="pow"></a>`pow(x,y)` | power | `pow(2,3)` | `8.` |
| <a id="exp"></a>`exp(x)` | e to the x | `exp(0)` | `1.` |
| <a id="ln"></a>`ln(x)` | natural logarithm | `ln(1)` | `0.` |
| <a id="log10"></a>`log10(x)` | base ten | `log10(100)` | `2.` |
| <a id="sin"></a>`sin(x)` | sine, radians | `sin(0)` | `0.` |
| <a id="cos"></a>`cos(x)` | cosine | `cos(0)` | `1.` |
| <a id="tan"></a>`tan(x)` | tangent | `tan(0)` | `0.` |
| <a id="asin"></a>`asin(x)` | arc sine | `asin(0)` | `0.` |
| <a id="acos"></a>`acos(x)` | arc cosine | `acos(1)` | `0.` |
| <a id="atan"></a>`atan(x)` | arc tangent | `atan(0)` | `0.` |
| <a id="rand"></a>`rand([a[,b]])` | random integer: any; 0 to a-1; a to b | `rand(5,5)` | `5` |

`log` is the same as `ln`. The library's [`/rand`](../gtflib/io.md#rand) prints one. See also
[time and chance](../../guides/tfscripting.md#time-and-chance).

```tf
/def roll = /echo You roll $[rand(1,6)].
```

```session
> /roll
You roll 1.
```

(The documentation tests fix the random numbers; yours will vary.)
