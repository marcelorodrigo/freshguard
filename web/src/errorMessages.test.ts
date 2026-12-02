import { describe, expect, it } from 'vitest';

import { ApiError, UNTYPED_PROBLEM } from './api';
import {
  PROBLEM_TYPES,
  errorMessageKey,
  fieldErrorKey,
  isProblem,
  isProblemType,
} from './errorMessages';
import { i18n } from './i18n';
import { en } from './locales/en';
import { ptBR } from './locales/pt-BR';

describe('errorMessageKey', () => {
  it.each(PROBLEM_TYPES)('maps %s to its own sentence', (type) => {
    const key = errorMessageKey(new ApiError(500, type, 'title'));

    expect(key).not.toBe('errors.unexpected');
    expect(key.startsWith('errors.')).toBe(true);
  });

  it('names a message every locale carries', () => {
    for (const type of PROBLEM_TYPES) {
      const key = errorMessageKey(new ApiError(500, type, 'title')).replace('errors.', '');
      const errors = en.errors as Record<string, string>;
      const portuguese = ptBR.errors as Record<string, string>;

      expect(errors[key], `en.errors.${key}`).toBeTruthy();
      expect(portuguese[key], `pt-BR.errors.${key}`).toBeTruthy();
    }
  });

  it('falls back to the generic sentence for a type it does not know', () => {
    expect(errorMessageKey(new ApiError(500, '/problems/something-new', 'boom'))).toBe(
      'errors.unexpected',
    );
    expect(errorMessageKey(new ApiError(502, UNTYPED_PROBLEM, 'gateway down'))).toBe(
      'errors.unexpected',
    );
  });

  it('maps a failed request to the transport message', () => {
    expect(errorMessageKey(new TypeError('fetch failed'))).toBe('errors.transport');
  });
});

describe('isProblemType', () => {
  it('accepts every type of the vocabulary and nothing else', () => {
    for (const type of PROBLEM_TYPES) {
      expect(isProblemType(type)).toBe(true);
    }

    expect(isProblemType('not_found')).toBe(false);
    expect(isProblemType('')).toBe(false);
  });
});

describe('isProblem', () => {
  it('matches on the type, not the status', () => {
    const failure = new ApiError(409, '/problems/batch-unavailable', 'Batch Unavailable');

    expect(isProblem(failure, '/problems/batch-unavailable')).toBe(true);
    expect(isProblem(failure, '/problems/last-admin')).toBe(false);
    expect(isProblem(new TypeError('fetch failed'), '/problems/batch-unavailable')).toBe(false);
  });
});

describe('fieldErrorKey', () => {
  it('maps rule tokens to their sentence', () => {
    expect(fieldErrorKey('required')).toBe('errors.required');
    expect(fieldErrorKey('unique')).toBe('errors.unique');
    expect(fieldErrorKey('invalid')).toBe('errors.invalid');
  });

  it('falls back to the generic validation sentence', () => {
    expect(fieldErrorKey('something_new')).toBe('errors.invalid_input');
  });
});

describe('the sentences', () => {
  it('are translated, not keys echoed back', () => {
    for (const type of PROBLEM_TYPES) {
      const key = errorMessageKey(new ApiError(500, type, 'title'));

      expect(i18n.global.t(key)).not.toBe(key);
    }
  });
});
