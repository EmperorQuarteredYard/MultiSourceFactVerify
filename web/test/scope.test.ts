import { describe, expect, it } from 'vitest';
import {
  ADOPTION_LABELS,
  STATE_LABELS,
  canUseRigor,
  isAdmin,
  adoptionLabel,
  rigorsFor,
  stateForStatus,
  statusLabel,
} from '../shared/domain/labels';
import { formatCredits, formatDateTime, formatPercent, parseTaskLines, truncate } from '../shared/ui/format';

describe('用户态映射', () => {
  const cases: Array<[string, string]> = [
    ['verify_queued', 'processing'],
    ['verify_processing', 'processing'],
    ['verify_retry_wait', 'processing'],
    ['verify_ready', 'processing'],
    ['verify_failed', 'pending'],
    ['verify_blocked', 'pending'],
    ['confirm_queued', 'pending'],
    ['confirm_processing', 'pending'],
    ['confirm_retry', 'pending'],
    ['finish', 'done'],
    ['ignore', 'archived'],
  ];

  it.each(cases)('%s → %s', (status, state) => {
    expect(stateForStatus(status)).toBe(state);
  });

  it('未知状态返回空串，交给界面显示原文', () => {
    expect(stateForStatus('nope')).toBe('');
    expect(statusLabel('confirm_queued')).toBe('待人工确认');
    expect(statusLabel('nope')).toBe('nope');
  });

  it('四个用户态都有中文标签', () => {
    expect(Object.keys(STATE_LABELS).sort()).toEqual(['archived', 'done', 'pending', 'processing']);
  });

  it('五值采纳情况都有标签，空值显示破折号', () => {
    expect(Object.keys(ADOPTION_LABELS).sort()).toEqual(['adopt', 'ambiguous', 'no_need', 'rewrite', 'undetermined']);
    expect(adoptionLabel('rewrite')).toBe('改写');
    expect(adoptionLabel(null)).toBe('—');
  });
});

describe('档位与权限作用域', () => {
  it('basic 用户看不到简洁档，cobuilder 全开', () => {
    expect(rigorsFor('basic')).toEqual(['full', 'norm']);
    expect(rigorsFor('cobuilder')).toEqual(['full', 'norm', 'lite']);
    expect(canUseRigor('basic', 'lite')).toBe(false);
    expect(canUseRigor('cobuilder', 'lite')).toBe(true);
  });

  it('服务端下发的 rigors 优先（不在本地按等级重算）', () => {
    expect(rigorsFor('basic', ['full', 'norm', 'lite'])).toEqual(['full', 'norm', 'lite']);
  });

  it('管理端入口只对 admin 展示', () => {
    expect(isAdmin('admin')).toBe(true);
    expect(isAdmin('user')).toBe(false);
    expect(isAdmin(undefined)).toBe(false);
  });
});

describe('展示格式化', () => {
  it('百分比保留一位小数', () => {
    expect(formatPercent(0)).toBe('0.0%');
    expect(formatPercent(0.257)).toBe('25.7%');
    expect(formatPercent(null)).toBe('—');
  });

  it('按字符截断，不切坏 emoji / 中文', () => {
    expect(truncate('一二三四五', 3)).toBe('一二三…');
    expect(truncate('abc', 3)).toBe('abc');
  });

  it('日期与积分', () => {
    expect(formatDateTime(null)).toBe('—');
    expect(formatDateTime('not-a-date')).toBe('—');
    expect(formatCredits(12)).toBe('12 积分');
  });

  it('粘贴文本按行拆成入库行，自动编号', () => {
    expect(parseTaskLines('第一行\n\n  第二行  \n')).toEqual([
      { row_seq: 1, fact_id: 'N0001', task_text: '第一行' },
      { row_seq: 2, fact_id: 'N0002', task_text: '第二行' },
    ]);
    expect(parseTaskLines('   ')).toEqual([]);
  });
});
