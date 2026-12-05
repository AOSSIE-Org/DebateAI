import { describe, expect, it, vi } from 'vitest';
import type { AxiosAdapter, InternalAxiosRequestConfig } from 'axios';
import api from '../api';
import { getServer } from '../server';

const SERVER_KEY = 'debateai:server';

function okAdapter() {
  return vi.fn<AxiosAdapter>(async (config: InternalAxiosRequestConfig) => ({
    data: { ok: true },
    status: 200,
    statusText: 'OK',
    headers: {},
    config,
  }));
}

describe('api client interceptors', () => {
  it('sets baseURL to the official server by default', async () => {
    const adapter = okAdapter();
    const res = await api.get('/health', { adapter });

    expect(res.data).toEqual({ ok: true });
    expect(adapter).toHaveBeenCalledTimes(1);
    expect(adapter.mock.calls[0][0].baseURL).toBe(getServer());
  });

  it('uses a valid custom server from localStorage as baseURL', async () => {
    localStorage.setItem(SERVER_KEY, 'https://custom.example.com');
    const adapter = okAdapter();

    await api.get('/profile', { adapter });

    expect(adapter).toHaveBeenCalledTimes(1);
    expect(adapter.mock.calls[0][0].baseURL).toBe('https://custom.example.com');
  });

  it('rejects before hitting network when stored custom server URL is invalid', async () => {
    localStorage.setItem(SERVER_KEY, 'ftp://bad.example.com');
    const adapter = okAdapter();

    await expect(api.get('/profile', { adapter })).rejects.toMatchObject({
      message: 'The custom server URL is invalid. Fix it, or switch to the official server.',
      userMessage: 'The custom server URL is invalid. Fix it, or switch to the official server.',
    });
    expect(adapter).not.toHaveBeenCalled();
  });

  it('attaches unreachable host message on network failure against custom server', async () => {
    localStorage.setItem(SERVER_KEY, 'https://custom.example.com');
    const adapter = vi.fn<AxiosAdapter>(async () => {
      throw new Error('Network Error');
    });

    await expect(api.get('/profile', { adapter })).rejects.toMatchObject({
      message: 'Network Error',
      userMessage: "Couldn't reach custom.example.com. Check the server URL and try again.",
    });
  });

  it('does not attach custom unreachable message for official server or HTTP error responses', async () => {
    const netAdapter = vi.fn<AxiosAdapter>(async () => {
      throw new Error('Network Error');
    });

    let caughtOfficial: Error & { userMessage?: string } | undefined;
    try {
      await api.get('/profile', { adapter: netAdapter });
    } catch (err) {
      caughtOfficial = err as Error & { userMessage?: string };
    }
    expect(caughtOfficial).toBeDefined();
    expect(caughtOfficial?.userMessage).toBeUndefined();

    localStorage.setItem(SERVER_KEY, 'https://custom.example.com');
    const httpErrAdapter = vi.fn<AxiosAdapter>(async () => {
      throw Object.assign(new Error('Request failed'), { response: { status: 500 } });
    });

    let caughtHttp: Error & { userMessage?: string } | undefined;
    try {
      await api.get('/profile', { adapter: httpErrAdapter });
    } catch (err) {
      caughtHttp = err as Error & { userMessage?: string };
    }
    expect(caughtHttp).toBeDefined();
    expect(caughtHttp?.userMessage).toBeUndefined();
  });
});
