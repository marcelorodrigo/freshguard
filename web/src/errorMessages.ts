import { ApiError } from './api';
import type { MessageSchema } from './locales/en';

/** A message key under `errors`, the only branch error text comes from. */
export type ErrorMessageKey = `errors.${keyof MessageSchema['errors']}`;

/**
 * The failure vocabulary of docs/adr/0001, in its table order. Every type the
 * API can answer is here: this list is what the screen-localized sentence map
 * is checked against, so a type the server adds is a missing key here.
 */
export const PROBLEM_TYPES = [
  '/problems/unauthorized',
  '/problems/forbidden',
  '/problems/bad-origin',
  '/problems/password-change-required',
  '/problems/not-found',
  '/problems/conflict',
  '/problems/location-has-batches',
  '/problems/batch-unavailable',
  '/problems/last-admin',
  '/problems/cannot-delete-self',
  '/problems/cannot-demote-self',
  '/problems/invalid-input',
  '/problems/invalid-barcode',
  '/problems/rate-limited',
  '/problems/upstream-unavailable',
  '/problems/internal',
  '/problems/unsupported-version',
  '/problems/unsupported-media-type',
] as const;

export type ProblemType = (typeof PROBLEM_TYPES)[number];

/** The one place a problem type becomes a sentence. */
const PROBLEM_KEYS: Record<ProblemType, ErrorMessageKey> = {
  '/problems/unauthorized': 'errors.unauthorized',
  '/problems/forbidden': 'errors.forbidden',
  '/problems/bad-origin': 'errors.bad_origin',
  '/problems/password-change-required': 'errors.password_change_required',
  '/problems/not-found': 'errors.not_found',
  '/problems/conflict': 'errors.conflict',
  '/problems/location-has-batches': 'errors.location_has_batches',
  '/problems/batch-unavailable': 'errors.batch_unavailable',
  '/problems/last-admin': 'errors.last_admin',
  '/problems/cannot-delete-self': 'errors.cannot_delete_self',
  '/problems/cannot-demote-self': 'errors.cannot_demote_self',
  '/problems/invalid-input': 'errors.invalid_input',
  '/problems/invalid-barcode': 'errors.invalid_barcode',
  '/problems/rate-limited': 'errors.rate_limited',
  '/problems/upstream-unavailable': 'errors.upstream_unavailable',
  '/problems/internal': 'errors.internal',
  '/problems/unsupported-version': 'errors.unsupported_version',
  '/problems/unsupported-media-type': 'errors.unsupported_media_type',
};

/** Rule tokens the server puts in `violations`, from docs/api.md. */
const FIELD_RULES = [
  'required',
  'max',
  'min',
  'email',
  'unique',
  'mismatch',
  'date',
  'exists',
  'cycle',
  'invalid',
  'format',
] as const;

type FieldRule = (typeof FIELD_RULES)[number];

/** Narrows a `type` member to one this app knows. */
export function isProblemType(type: string): type is ProblemType {
  return (PROBLEM_TYPES as readonly string[]).includes(type);
}

/**
 * Whether a failure is the given problem type. Screens that answer one type
 * with their own screen copy use this instead of comparing strings.
 */
export function isProblem(failure: unknown, type: ProblemType): boolean {
  return failure instanceof ApiError && failure.type === type;
}

/**
 * Maps a failure to a localized message. The server answers a problem type,
 * never prose, so the screen picks the sentence; anything unrecognized is
 * generic.
 */
export function errorMessageKey(failure: unknown): ErrorMessageKey {
  if (failure instanceof ApiError && isProblemType(failure.type)) {
    return PROBLEM_KEYS[failure.type];
  }

  return failure instanceof ApiError ? 'errors.unexpected' : 'errors.transport';
}

/** Maps a validation rule token to the sentence shown under its field. */
export function fieldErrorKey(rule: string): ErrorMessageKey {
  const known = FIELD_RULES.includes(rule as FieldRule);
  return known ? `errors.${rule as FieldRule}` : 'errors.invalid_input';
}
