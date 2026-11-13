/**
 * The demo world is the acceptance surface for the static build: every value a
 * page shows must be derivable from the contracts or explicitly marked DEMO.
 */
import { describe, expect, it } from 'vitest';
import { buildWorld, ADOPTION, RIGORS, SIGNUP_POLICY, USER_STATES, userState } from '@shared/mock/world';
import { CONTRACTS } from '@shared/types/contracts';

describe('demo world', () => {
  it('derives rigors from the contract, not from a hardcoded list', () => {
    const expected = (CONTRACTS as any)['ws.hello'].expected.body.payload.rigors;
    expect(RIGORS.cobuilder).toEqual(expected);
    expect(RIGORS.basic).not.toContain('lite'); // B7
  });

  it('keeps public signup off when the contract says invite-only', () => {
    const fixtures = (CONTRACTS as any)['rest.auth.register.public'].fixtures;
    expect(SIGNUP_POLICY.require_invite_code).toBe(!fixtures.public_signup_enabled);
  });

  it('covers every user state with at least one demo item', () => {
    const world = buildWorld();
    const states = new Set(world.items.map((it) => it.state));
    for (const key of Object.keys(USER_STATES)) expect(states.has(key)).toBe(true);
  });

  it('never puts a hidden argument field in the user item view', () => {
    // B5: `argument` must not be a field on the user projection.
    const world = buildWorld();
    for (const it of world.items) {
      expect(Object.keys(it)).not.toContain('argument');
      for (const section of (it.illusion?.content as any[]) || []) {
        for (const ev of section.verification_note.content) expect(Object.keys(ev)).not.toContain('argument');
      }
    }
  });

  it('pins the adoption enum to the contract labels', () => {
    expect(ADOPTION.map((a) => a.value)).toEqual(['adopt', 'rewrite', 'undetermined', 'no_need', 'ambiguous']);
  });

  it('maps editing to the pending state (Q8)', () => {
    expect(userState('editing')?.key).toBe('pending');
    expect(userState('verifying')?.key).toBe('processing');
    expect(userState('submitted')?.key).toBe('done');
    expect(userState('archived')?.key).toBe('archived');
  });
});
