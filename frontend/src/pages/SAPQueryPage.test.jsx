import React from 'react';
import { fireEvent, render, screen, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { SAPQueryPage } from './SAPQueryPage';

function pickDates(from, to) {
  fireEvent.click(screen.getByRole('button', { name: /变更日期/ }));
  fireEvent.change(screen.getByLabelText('开始日期'), { target: { value: from } });
  fireEvent.change(screen.getByLabelText('结束日期'), { target: { value: to } });
  fireEvent.click(screen.getByRole('button', { name: '完成' }));
}

it('queries both SAP sources independently and shows errors without hiding successful results', async () => {
  const fetchMock = vi.fn(async (_url, options) => {
    const body = JSON.parse(options.body);
    if (body.source === 'SG') return { ok: false, status: 502, json: async () => ({ error: 'SG 不可用' }) };
    return { ok: true, json: async () => ({ source: 'KK', fetched: 2, items: [{ AUFNR: '30222644', VBELN: 'SO-1' }] }) };
  });
  vi.stubGlobal('fetch', fetchMock);
  render(<SAPQueryPage />);
  pickDates('2026-01-01', '2026-01-31');
  fireEvent.change(screen.getByLabelText('生产订单 · AUFNR（可选）'), { target: { value: '30222644' } });
  fireEvent.click(screen.getByRole('button', { name: '查询 KK 和 SG' }));
  expect(await within(screen.getByRole('region', { name: 'KK 查询结果' })).findByText('30222644')).toBeInTheDocument();
  expect(await within(screen.getByRole('region', { name: 'SG 查询结果' })).findByText('SG 不可用')).toBeInTheDocument();
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toMatchObject({ source: 'KK', start: '2026-01-01', end: '2026-01-31', order: '30222644' });
});

it('fills both dates when a quick month is picked', () => {
  render(<SAPQueryPage />);
  fireEvent.click(screen.getByRole('button', { name: /变更日期/ }));
  const year = new Date().getFullYear();
  fireEvent.click(screen.getByRole('button', { name: '1月' }));
  expect(screen.getByLabelText('开始日期')).toHaveValue(`${year}-01-01`);
  expect(screen.getByLabelText('结束日期')).toHaveValue(`${year}-01-31`);
});

it('rejects a range longer than 31 days', () => {
  render(<SAPQueryPage />);
  pickDates('2026-01-01', '2026-02-15');
  fireEvent.click(screen.getByRole('button', { name: '查询 KK 和 SG' }));
  expect(screen.getByRole('alert')).toHaveTextContent('最多 31 天');
});
