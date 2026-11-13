/**
 * Page-level rendering tests: the three front-ends must render their shell in
 * demo mode without a backend. These assert the display rules the design doc
 * pins, not the layout.
 */
import { describe, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { ApiError } from '@shared/api/errors';
import {
  AdoptionBadge, StateBadge, TaskBadge, fmtPct, fmtNum, userStateOf,
} from '@shared/ui/kit';

describe('user-state rendering (05 §1.6)', () => {
  it('never renders an internal status name', () => {
    const markup = renderToStaticMarkup(<StateBadge item={{ status: 'retry_wait' }} />);
    expect(markup).toContain('处理中');
    expect(markup).not.toContain('retry_wait');
  });

  it('maps every internal status into the four user states', () => {
    expect(userStateOf({ status: 'queued' })).toBe('processing');
    expect(userStateOf({ status: 'editing' })).toBe('pending');
    expect(userStateOf({ status: 'submitted' })).toBe('done');
    expect(userStateOf({ status: 'archived' })).toBe('archived');
  });

  it('prefers the state field the demo attaches', () => {
    expect(userStateOf({ state: 'done', status: 'queued' })).toBe('done');
  });
});

describe('badges', () => {
  it('renders an adoption label and an em dash for empty', () => {
    expect(renderToStaticMarkup(<AdoptionBadge value="rewrite" />)).toContain('改写');
    expect(renderToStaticMarkup(<AdoptionBadge />)).toContain('—');
  });

  it('renders a task status label', () => {
    expect(renderToStaticMarkup(<TaskBadge status="running" />)).toContain('运行中');
  });
});

describe('formatters', () => {
  it('formats percentages and numbers without throwing on undefined', () => {
    expect(fmtPct(0.978, 1)).toBe('97.8%');
    expect(fmtPct(undefined)).toBe('—');
    expect(fmtNum(1240)).toBe('1,240');
    expect(fmtNum(undefined)).toBe('—');
  });
});

describe('errors', () => {
  it('carries the contract error shape', () => {
    const e = new ApiError(409, { code: 'E_RETRY_LIMIT', message: 'x', scope: 'item' });
    expect(e.code).toBe('E_RETRY_LIMIT');
    expect(e.body?.scope).toBe('item');
    expect(e.isUserActionable).toBe(true);
  });

  it('treats E_INTERNAL as not actionable', () => {
    const e = new ApiError(500, { code: 'E_INTERNAL', message: 'x' });
    expect(e.isUserActionable).toBe(false);
  });
});

void vi;
