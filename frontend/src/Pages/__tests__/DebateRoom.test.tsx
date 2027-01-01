import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import DebateRoom from '../DebateRoom';

vi.mock('@/services/vsbot', () => ({
  sendDebateMessage: vi.fn(),
  judgeDebate: vi.fn(),
  concedeDebate: vi.fn(),
}));

let recognition: FakeRecognition;

class FakeRecognition {
  onend: (() => void) | null = null;
  start = vi.fn();
  stop = vi.fn();
  constructor() {
    // eslint-disable-next-line @typescript-eslint/no-this-alias
    recognition = this;
  }
}

const renderRoom = () =>
  render(
    <MemoryRouter
      initialEntries={[
        {
          pathname: '/debate',
          state: {
            debateId: 'debate-1',
            botName: 'Rookie Rick',
            botLevel: 'Easy',
            topic: 'Testing',
            stance: 'For',
            userId: 'user-1',
            phaseTimings: [{ name: 'Opening Statements', time: 60 }],
          },
        },
      ]}
    >
      <DebateRoom />
    </MemoryRouter>
  );

describe('DebateRoom voice input', () => {
  beforeEach(() => {
    sessionStorage.clear();
    vi.stubGlobal('SpeechRecognition', FakeRecognition);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('shows and announces when listening starts and stops', async () => {
    renderRoom();
    const status = screen.getByRole('status');
    const idle = screen.getByRole('button', { name: 'Start voice input' });
    expect(idle.querySelector('.lucide-mic-off')).toBeInTheDocument();
    expect(status).toHaveTextContent('Voice input off');

    await userEvent.click(idle);

    const active = screen.getByRole('button', { name: 'Stop listening' });
    expect(recognition.start).toHaveBeenCalledOnce();
    expect(active.querySelector('.lucide-mic')).toBeInTheDocument();
    expect(active.querySelector('.lucide-mic-off')).not.toBeInTheDocument();
    expect(screen.getByPlaceholderText('Listening...')).toBeInTheDocument();
    expect(status).toHaveTextContent('Listening');

    // The browser can end recognition by itself, e.g. after silence.
    act(() => recognition.onend?.());

    expect(screen.getByRole('button', { name: 'Start voice input' })).toBeInTheDocument();
    expect(status).toHaveTextContent('Voice input off');
  });
});
