import { describe, expect, it, vi } from 'vitest';
import {
  generateDebateReportHtml,
  downloadDebateReportPdf,
  DebateReportData,
} from '../debateReportPdf';

const mockReportData: DebateReportData = {
  topic: 'Universal Basic Income is essential',
  matchType: 'AI Bot Arena',
  date: 'Monday, November 30, 2026, 12:00 PM',
  player1: {
    name: 'Alex',
    stance: 'For',
    totalScore: 35,
    ratingImpact: '1250.00 (+15.00)',
  },
  player2: {
    name: 'Aristotle',
    stance: 'Against',
    totalScore: 28,
  },
  scoreBreakdown: [
    {
      roundName: 'Opening Statements',
      player1Score: 9,
      player1Feedback: 'Strong empirical evidence presented.',
      player2Score: 7,
      player2Feedback: 'Addressed fiscal implications well.',
    },
    {
      roundName: 'Cross-Examination & Rebuttals',
      player1Score: 8,
      player1Feedback: 'Defended inflationary risks.',
      player2Score: 7,
      player2Feedback: 'Asked pertinent counter-questions.',
    },
    {
      roundName: 'Closing Arguments',
      player1Score: 9,
      player1Feedback: 'Compelling summary of social safety net.',
      player2Score: 7,
      player2Feedback: 'Reiterated work incentive concerns.',
    },
  ],
  verdict: {
    winner: 'Alex',
    reason: 'Alex demonstrated superior argumentation and cited stronger evidence.',
    congratulations: 'Outstanding intellectual performance!',
  },
  coachRecommendations: [
    {
      title: 'Strengthen Argument',
      description: 'Master the art of crafting persuasive arguments.',
    },
  ],
  messages: [
    {
      sender: 'User',
      phase: 'Opening Statement',
      text: 'UBI eliminates extreme poverty effectively.',
    },
    {
      sender: 'Aristotle',
      phase: 'Opening Statement',
      text: 'UBI creates unsustainable government debt.',
    },
  ],
};

describe('debateReportPdf utility', () => {
  it('generates complete HTML document with all report sections', () => {
    const html = generateDebateReportHtml(mockReportData);

    // Branding & Header
    expect(html).toContain('DebateAI');
    expect(html).toContain('AOSSIE • Open Source Intellectual Arena');
    expect(html).toContain('Performance Report');

    // Metadata
    expect(html).toContain('Universal Basic Income is essential');
    expect(html).toContain('Monday, November 30, 2026, 12:00 PM');
    expect(html).toContain('AI Bot Arena');

    // Players & Winner
    expect(html).toContain('Alex');
    expect(html).toContain('Aristotle');
    expect(html).toContain('🏆 Debate Winner');
    expect(html).toContain('35');
    expect(html).toContain('28');

    // Scorecard Table
    expect(html).toContain('Detailed Round Scorecard');
    expect(html).toContain('Opening Statements');
    expect(html).toContain('Strong empirical evidence presented.');
    expect(html).toContain('Addressed fiscal implications well.');

    // Verdict Box
    expect(html).toContain('Official Verdict: Alex Wins!');
    expect(html).toContain('Outstanding intellectual performance!');
    expect(html).toContain('Alex demonstrated superior argumentation');

    // Coach Recommendations
    expect(html).toContain('Skills to Improve (Debate Coach Recommendations)');
    expect(html).toContain('Strengthen Argument');

    // Dialogue Transcript
    expect(html).toContain('Debate Dialogue & Arguments Transcript');
    expect(html).toContain('UBI eliminates extreme poverty effectively.');
    expect(html).toContain('UBI creates unsustainable government debt.');

    // Verification Footer
    expect(html).toContain('Verified Debate Record');
  });

  it('safely escapes special characters to prevent HTML injection', () => {
    const unsafeData: DebateReportData = {
      ...mockReportData,
      topic: 'AI <script>alert("xss")</script> & Ethics',
      player1: {
        ...mockReportData.player1,
        name: 'User <b>One</b>',
      },
    };

    const html = generateDebateReportHtml(unsafeData);
    expect(html).not.toContain('<script>alert');
    expect(html).toContain('&lt;script&gt;alert(&quot;xss&quot;)&lt;/script&gt; &amp; Ethics');
    expect(html).toContain('User &lt;b&gt;One&lt;/b&gt;');
  });

  it('renders graceful fallback when messages array is empty', () => {
    const dataWithoutMessages: DebateReportData = {
      ...mockReportData,
      messages: [],
    };

    const html = generateDebateReportHtml(dataWithoutMessages);
    expect(html).toContain('evaluated in real-time by the DebateAI judge');
  });

  it('opens printable window when downloadDebateReportPdf is called', () => {
    const mockDocument = {
      title: '',
      open: vi.fn(),
      write: vi.fn(),
      close: vi.fn(),
    };
    const mockWindow = {
      document: mockDocument,
    };
    const openSpy = vi.spyOn(window, 'open').mockReturnValue(mockWindow as unknown as Window);

    downloadDebateReportPdf(mockReportData);

    expect(openSpy).toHaveBeenCalledWith('', '_blank');
    expect(mockDocument.write).toHaveBeenCalled();
    expect(mockDocument.close).toHaveBeenCalled();

    openSpy.mockRestore();
  });
});
