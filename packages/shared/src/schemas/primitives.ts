import { z } from "zod";

/** Primitive wire formats shared by all DTOs. */
export const Uuid = z.uuid();
/** Integer minor units (cents); always a JS safe integer (|v| <= 1e13 by contract). */
export const Minor = z.int();
export const DateString = z.string().regex(/^\d{4}-\d{2}-\d{2}$/, "expected YYYY-MM-DD");
export const MonthString = z.string().regex(/^\d{4}-(0[1-9]|1[0-2])$/, "expected YYYY-MM");
/** RFC 3339 timestamp as sent by Go (fractional seconds and offsets allowed). */
export const Timestamp = z.string().regex(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/, "expected RFC 3339 timestamp");
/** Exact decimals stay strings: FX rate, split divisor, quantity. */
export const DecimalString = z.string().regex(/^-?\d+(\.\d+)?$/, "expected a plain decimal string");
export const CurrencyCode = z.string().regex(/^[A-Z]{3}$/, "expected an ISO 4217 code");
export const HexColor = z.string().regex(/^#[0-9A-Fa-f]{6}$/, "expected #RRGGBB");
