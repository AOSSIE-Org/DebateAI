/**
 * DebateAI - Official Debate Performance Report (PDF / Printable Document Generator)
 * Generates an executive, portfolio-ready Debate Performance Report containing:
 * - Branded Header & Match Metadata
 * - Participant Stances and Total Scores
 * - Comprehensive Round-by-Round Scorecard Table
 * - Complete Formatted Transcript of Arguments
 * - Certified AI Verdict & Debate Coach Feedback
 */

export interface DebateReportMessage {
  sender: string;
  text: string;
  phase?: string;
  side?: 'for' | 'against' | 'player1' | 'player2';
}

export interface DebateReportScoreRow {
  roundName: string;
  player1Score: number;
  player1Feedback: string;
  player2Score: number;
  player2Feedback: string;
}

export interface DebateReportData {
  topic: string;
  matchType: string;
  date?: string;
  player1: {
    name: string;
    stance: string;
    totalScore: number;
    ratingImpact?: string;
  };
  player2: {
    name: string;
    stance: string;
    totalScore: number;
    ratingImpact?: string;
  };
  scoreBreakdown: DebateReportScoreRow[];
  verdict: {
    winner: string;
    reason: string;
    congratulations?: string;
  };
  coachRecommendations?: Array<{
    title: string;
    description: string;
  }>;
  messages?: DebateReportMessage[];
}

function escapeHtml(str: string | undefined | null): string {
  if (!str) return '';
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#039;');
}

export function generateDebateReportHtml(data: DebateReportData): string {
  const formattedDate =
    data.date ||
    new Date().toLocaleDateString('en-US', {
      weekday: 'long',
      year: 'numeric',
      month: 'long',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });

  const winnerNormalized = (data.verdict.winner || '').trim().toLowerCase();
  const p1NameNormalized = (data.player1.name || '').trim().toLowerCase();
  const p2NameNormalized = (data.player2.name || '').trim().toLowerCase();
  const p1StanceNormalized = (data.player1.stance || '').trim().toLowerCase();
  const p2StanceNormalized = (data.player2.stance || '').trim().toLowerCase();

  let p1Won = false;
  let p2Won = false;

  if (winnerNormalized === 'for' || winnerNormalized === 'against') {
    p1Won = p1StanceNormalized === winnerNormalized;
    p2Won = !p1Won && p2StanceNormalized === winnerNormalized;
  } else if (winnerNormalized === 'user') {
    p1Won = true;
  } else if (winnerNormalized === 'bot') {
    p2Won = true;
  } else if (winnerNormalized !== '') {
    p1Won = p1NameNormalized !== '' && winnerNormalized === p1NameNormalized;
    p2Won = !p1Won && p2NameNormalized !== '' && winnerNormalized === p2NameNormalized;
  }

  const scorecardRowsHtml = data.scoreBreakdown
    .map(
      (row) => `
      <tr>
        <td class="round-col">
          <strong>${escapeHtml(row.roundName)}</strong>
        </td>
        <td class="score-cell">
          <div class="score-badge">${escapeHtml(String(row.player1Score))} pts</div>
          <div class="score-feedback">${escapeHtml(row.player1Feedback)}</div>
        </td>
        <td class="score-cell">
          <div class="score-badge">${escapeHtml(String(row.player2Score))} pts</div>
          <div class="score-feedback">${escapeHtml(row.player2Feedback)}</div>
        </td>
      </tr>
    `
    )
    .join('');

  const messagesHtml =
    data.messages && data.messages.length > 0
      ? data.messages
          .map((msg, index) => {
            const senderLower = (msg.sender || '').toLowerCase();
            const isJudge = senderLower.includes('judge');

            let isP1 = false;
            if (!isJudge) {
              if (msg.side === 'player1') {
                isP1 = true;
              } else if (msg.side === 'player2') {
                isP1 = false;
              } else if (msg.side === 'for' || msg.side === 'against') {
                if (p1StanceNormalized === msg.side) {
                  isP1 = true;
                } else if (p2StanceNormalized === msg.side) {
                  isP1 = false;
                } else {
                  isP1 = msg.side === 'for';
                }
              } else {
                isP1 =
                  senderLower.includes('user') ||
                  (p1NameNormalized !== '' && senderLower.includes(p1NameNormalized));
              }
            }
            const cardClass = isJudge
              ? 'msg-judge'
              : isP1
              ? 'msg-p1'
              : 'msg-p2';

            const senderLabel = isJudge
              ? 'AI Judge'
              : isP1
              ? `${escapeHtml(data.player1.name)} (${escapeHtml(data.player1.stance)})`
              : `${escapeHtml(data.player2.name)} (${escapeHtml(data.player2.stance)})`;

            return `
        <div class="message-card ${cardClass} page-break-avoid">
          <div class="msg-header">
            <span class="msg-sender">${senderLabel}</span>
            ${
              msg.phase
                ? `<span class="msg-phase">${escapeHtml(msg.phase)}</span>`
                : `<span class="msg-phase">Turn #${index + 1}</span>`
            }
          </div>
          <div class="msg-body">${escapeHtml(msg.text)}</div>
        </div>
      `;
          })
          .join('')
      : `
        <div class="no-transcript-note">
          <p>The dialogue was evaluated in real-time by the DebateAI judge during the live debate rounds.</p>
        </div>
      `;

  const coachSkillsHtml =
    data.coachRecommendations && data.coachRecommendations.length > 0
      ? data.coachRecommendations
          .map(
            (skill) => `
        <div class="coach-skill-card">
          <div class="skill-title">🎯 ${escapeHtml(skill.title)}</div>
          <div class="skill-desc">${escapeHtml(skill.description)}</div>
        </div>
      `
          )
          .join('')
      : '';

  return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>DebateAI_Report_${escapeHtml(
    data.topic.replace(/[^a-zA-Z0-9_-]/g, '_').substring(0, 35)
  )}</title>
  <style>
    * {
      box-sizing: border-box;
      margin: 0;
      padding: 0;
    }
    body {
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
      color: #1e293b;
      background-color: #f1f5f9;
      line-height: 1.5;
      font-size: 14px;
      -webkit-font-smoothing: antialiased;
    }
    .action-bar {
      position: sticky;
      top: 0;
      z-index: 999;
      background: #0f172a;
      color: #f8fafc;
      padding: 12px 24px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
    }
    .action-bar .tip {
      font-size: 13px;
      color: #94a3b8;
    }
    .action-bar .tip strong {
      color: #fb923c;
    }
    .action-buttons {
      display: flex;
      gap: 12px;
    }
    .btn {
      padding: 8px 18px;
      border-radius: 9999px;
      font-weight: 600;
      font-size: 13px;
      cursor: pointer;
      border: none;
      transition: all 0.2s;
    }
    .btn-print {
      background: linear-gradient(135deg, #f97316, #ea580c);
      color: #ffffff;
      box-shadow: 0 2px 8px rgba(249, 115, 22, 0.4);
    }
    .btn-print:hover {
      background: linear-gradient(135deg, #ea580c, #c2410c);
    }
    .btn-close {
      background: #334155;
      color: #f8fafc;
    }
    .btn-close:hover {
      background: #475569;
    }
    .report-container {
      max-width: 900px;
      margin: 24px auto 48px auto;
      background: #ffffff;
      padding: 40px 48px;
      border-radius: 12px;
      box-shadow: 0 4px 20px rgba(0, 0, 0, 0.08);
    }
    .page-break-avoid {
      page-break-inside: avoid;
      break-inside: avoid;
    }
    .header-section {
      display: flex;
      align-items: center;
      justify-content: space-between;
      border-bottom: 3px solid #f97316;
      padding-bottom: 20px;
      margin-bottom: 24px;
    }
    .brand-group {
      display: flex;
      align-items: center;
      gap: 14px;
    }
    .brand-logo-svg {
      width: 48px;
      height: 48px;
    }
    .brand-text h1 {
      font-size: 24px;
      font-weight: 800;
      color: #0f172a;
      letter-spacing: -0.5px;
      line-height: 1.1;
    }
    .brand-text h1 span {
      color: #f97316;
    }
    .brand-text p {
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: 1px;
      color: #64748b;
      margin-top: 3px;
      font-weight: 600;
    }
    .report-title-badge {
      text-align: right;
    }
    .report-title-badge h2 {
      font-size: 18px;
      font-weight: 800;
      color: #0f172a;
      text-transform: uppercase;
      letter-spacing: 0.5px;
    }
    .report-title-badge .stamp {
      display: inline-block;
      margin-top: 4px;
      background: #fff7ed;
      color: #c2410c;
      border: 1px solid #ffedd5;
      padding: 3px 10px;
      border-radius: 9999px;
      font-size: 11px;
      font-weight: 700;
    }
    .metadata-card {
      background: #f8fafc;
      border: 1px solid #e2e8f0;
      border-radius: 8px;
      padding: 16px 20px;
      margin-bottom: 24px;
      display: grid;
      grid-template-columns: 2fr 1fr;
      gap: 16px;
    }
    .meta-item strong {
      display: block;
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: 0.5px;
      color: #64748b;
      margin-bottom: 4px;
    }
    .meta-item span {
      font-size: 15px;
      font-weight: 600;
      color: #0f172a;
    }
    .participants-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 16px;
      margin-bottom: 28px;
    }
    .player-card {
      background: #ffffff;
      border: 2px solid #e2e8f0;
      border-radius: 10px;
      padding: 18px;
      position: relative;
    }
    .player-card.winner {
      border-color: #f97316;
      background: #fffbf7;
    }
    .player-header {
      display: flex;
      justify-content: space-between;
      align-items: flex-start;
      margin-bottom: 12px;
    }
    .player-name {
      font-size: 18px;
      font-weight: 700;
      color: #0f172a;
    }
    .player-stance-tag {
      padding: 3px 10px;
      border-radius: 9999px;
      font-size: 11px;
      font-weight: 700;
      text-transform: uppercase;
    }
    .stance-for {
      background: #dcfce7;
      color: #15803d;
    }
    .stance-against {
      background: #fee2e2;
      color: #b91c1c;
    }
    .player-score-box {
      display: flex;
      align-items: baseline;
      gap: 6px;
      margin-top: 8px;
    }
    .player-score-num {
      font-size: 28px;
      font-weight: 800;
      color: #0f172a;
    }
    .player-score-max {
      font-size: 13px;
      color: #64748b;
      font-weight: 500;
    }
    .winner-ribbon {
      display: inline-block;
      margin-top: 6px;
      background: #ea580c;
      color: #ffffff;
      font-size: 11px;
      font-weight: 700;
      padding: 2px 8px;
      border-radius: 4px;
      text-transform: uppercase;
      letter-spacing: 0.5px;
    }
    .section-title {
      font-size: 16px;
      font-weight: 700;
      color: #0f172a;
      margin-bottom: 12px;
      display: flex;
      align-items: center;
      gap: 8px;
      border-left: 4px solid #f97316;
      padding-left: 10px;
      text-transform: uppercase;
      letter-spacing: 0.5px;
    }
    .scorecard-table {
      width: 100%;
      border-collapse: collapse;
      margin-bottom: 28px;
    }
    .scorecard-table th {
      background: #0f172a;
      color: #ffffff;
      text-align: left;
      padding: 10px 14px;
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: 0.5px;
    }
    .scorecard-table td {
      padding: 12px 14px;
      border-bottom: 1px solid #e2e8f0;
      vertical-align: top;
    }
    .scorecard-table tr:nth-child(even) td {
      background: #f8fafc;
    }
    .scorecard-table .round-col {
      width: 25%;
      font-size: 13px;
      color: #1e293b;
    }
    .scorecard-table .score-cell {
      width: 37.5%;
    }
    .score-badge {
      display: inline-block;
      font-weight: 700;
      font-size: 13px;
      color: #0f172a;
      background: #e2e8f0;
      padding: 2px 8px;
      border-radius: 4px;
      margin-bottom: 4px;
    }
    .score-feedback {
      font-size: 12px;
      color: #475569;
      line-height: 1.4;
    }
    .scorecard-table tfoot td {
      background: #fff7ed !important;
      font-weight: 700;
      border-top: 2px solid #f97316;
      border-bottom: none;
      padding: 14px;
      font-size: 14px;
      color: #0f172a;
    }
    .verdict-box {
      background: linear-gradient(135deg, #fff7ed 0%, #ffedd5 100%);
      border: 2px solid #fdba74;
      border-radius: 10px;
      padding: 20px;
      margin-bottom: 28px;
    }
    .verdict-header {
      display: flex;
      align-items: center;
      gap: 10px;
      margin-bottom: 8px;
    }
    .verdict-badge {
      font-size: 20px;
      font-weight: 800;
      color: #c2410c;
    }
    .verdict-congrats {
      font-size: 14px;
      font-weight: 600;
      color: #9a3412;
      margin-bottom: 8px;
    }
    .verdict-reason {
      font-size: 13px;
      color: #431407;
      line-height: 1.6;
    }
    .coach-section {
      margin-bottom: 28px;
    }
    .coach-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 14px;
      margin-top: 10px;
    }
    .coach-skill-card {
      background: #f8fafc;
      border: 1px solid #e2e8f0;
      border-radius: 8px;
      padding: 14px;
    }
    .skill-title {
      font-weight: 700;
      font-size: 13px;
      color: #0f172a;
      margin-bottom: 4px;
    }
    .skill-desc {
      font-size: 12px;
      color: #475569;
      line-height: 1.4;
    }
    .transcript-section {
      margin-bottom: 28px;
    }
    .message-card {
      border: 1px solid #e2e8f0;
      border-radius: 8px;
      padding: 12px 16px;
      margin-bottom: 12px;
      background: #ffffff;
    }
    .msg-p1 {
      border-left: 4px solid #10b981;
      background: #f0fdf4;
    }
    .msg-p2 {
      border-left: 4px solid #f97316;
      background: #fff7ed;
    }
    .msg-judge {
      border-left: 4px solid #6366f1;
      background: #f5f3ff;
    }
    .msg-header {
      display: flex;
      justify-content: space-between;
      margin-bottom: 6px;
      font-size: 12px;
    }
    .msg-sender {
      font-weight: 700;
      color: #0f172a;
    }
    .msg-phase {
      color: #64748b;
      font-weight: 600;
      text-transform: uppercase;
      font-size: 10px;
      letter-spacing: 0.5px;
    }
    .msg-body {
      font-size: 13px;
      color: #334155;
      line-height: 1.5;
      white-space: pre-wrap;
    }
    .no-transcript-note {
      background: #f8fafc;
      padding: 16px;
      border-radius: 8px;
      color: #64748b;
      font-style: italic;
      text-align: center;
      font-size: 13px;
    }
    .footer-section {
      margin-top: 36px;
      border-top: 1px solid #e2e8f0;
      padding-top: 16px;
      text-align: center;
      font-size: 11px;
      color: #94a3b8;
    }
    .footer-section p {
      margin-bottom: 4px;
    }
    .footer-section strong {
      color: #64748b;
    }
    @media print {
      body {
        background: #ffffff !important;
        font-size: 12px !important;
      }
      .action-bar {
        display: none !important;
      }
      .report-container {
        margin: 0 !important;
        padding: 0 !important;
        box-shadow: none !important;
        max-width: 100% !important;
        border-radius: 0 !important;
      }
      @page {
        size: A4;
        margin: 14mm 16mm;
      }
      * {
        -webkit-print-color-adjust: exact !important;
        print-color-adjust: exact !important;
      }
      .page-break-avoid {
        page-break-inside: avoid !important;
        break-inside: avoid !important;
      }
    }
  </style>
</head>
<body>
  <div class="action-bar no-print">
    <div class="tip">
      To save your report as PDF: Click <strong>"Save"</strong> and select <strong>"Save as PDF"</strong> in the destination menu.
    </div>
    <div class="action-buttons">
      <button class="btn btn-print" onclick="window.print()">Save</button>
      <button class="btn btn-close" onclick="window.close()">✕ Close</button>
    </div>
  </div>

  <div class="report-container">
    <!-- Header -->
    <div class="header-section">
      <div class="brand-group">
        <svg class="brand-logo-svg" viewBox="502 386 1046 969" xmlns="http://www.w3.org/2000/svg">
          <path fill="#f97316" fill-rule="evenodd" d="M765.1 1181.1C763.0 1179.0 762.0 1172.8 759.0 1144.0C757.0 1124.6 756.4 1119.0 751.6 1078.0C750.2 1066.2 747.7 1043.7 746.0 1028.0C739.0 963.4 738.0 954.0 736.5 942.0C734.9 929.2 728.3 869.9 727.3 859.9C726.4 850.7 725.0 851.0 767.8 851.0L804.1 851.0 L806.9 854.0C809.6 857.0 809.7 857.6 810.9 874.8C812.3 895.5 814.3 912.3 816.5 923.5C817.3 927.9 817.8 932.6 817.5 933.9C817.2 935.2 817.6 937.2 818.4 938.5C819.2 939.7 820.4 943.6 821.0 947.1C821.7 950.6 822.7 954.6 823.3 956.0C823.8 957.4 824.8 961.0 825.5 964.0C826.2 967.0 828.4 974.0 830.4 979.5C832.4 985.0 834.0 990.2 834.0 991.1C834.0 991.9 834.5 993.1 835.2 993.8C836.4 995.0 841.0 1008.3 841.0 1010.7C841.0 1012.9 837.3 1025.7 832.0 1042.0C829.4 1050.0 824.0 1066.4 820.1 1078.5C798.0 1146.2 786.5 1180.4 785.3 1181.6C783.0 1183.9 767.5 1183.5 765.1 1181.1ZM820.2 1180.8C818.2 1178.8 817.8 1180.0 835.5 1126.0C840.1 1112.0 845.3 1096.0 847.0 1090.5C848.7 1085.0 854.8 1066.1 860.5 1048.5C866.2 1030.9 871.4 1014.6 872.1 1012.3C873.2 1008.5 873.0 1007.5 869.7 999.3C856.2 965.6 846.1 924.2 842.3 887.0C836.7 830.9 842.6 774.6 860.1 718.5C869.9 687.3 874.8 675.7 878.7 675.2C880.6 674.9 911.0 689.8 917.0 694.0C918.4 695.0 920.5 696.1 921.8 696.5C925.6 697.6 931.0 703.0 931.0 705.5C931.0 706.7 930.3 709.5 929.4 711.6C921.4 730.6 912.5 760.8 908.9 781.0C903.2 812.8 902.0 839.7 904.5 875.5C905.4 887.6 906.8 899.8 907.6 902.6C908.4 905.4 909.3 911.0 909.5 915.0C909.8 919.0 910.4 922.7 910.9 923.4C911.3 924.0 912.1 927.2 912.5 930.5C913.1 936.5 916.0 946.8 918.5 952.5C919.3 954.1 920.2 957.1 920.5 959.0C920.9 960.9 921.9 963.6 922.8 965.0C924.8 968.0 928.7 977.2 930.2 981.9C930.7 983.8 931.8 986.3 932.5 987.4C934.4 990.4 937.3 1000.9 936.7 1002.8C936.4 1003.7 934.8 1008.3 933.0 1013.0C929.3 1023.1 924.6 1036.3 922.0 1044.0C921.0 1047.0 918.7 1053.3 917.0 1058.0C906.6 1086.3 901.9 1100.3 902.4 1101.6C902.7 1102.5 905.0 1102.1 910.7 1100.3C915.0 1098.9 921.2 1097.0 924.5 1096.0C927.8 1095.0 937.7 1091.7 946.5 1088.7C988.6 1074.2 988.1 1074.3 998.0 1084.5C1000.5 1087.1 1007.0 1093.2 1012.6 1098.0C1026.7 1110.4 1026.2 1107.8 1020.1 1139.2C1014.1 1169.4 1013.3 1172.0 1009.3 1172.0C1006.3 1172.0 993.2 1163.3 978.6 1151.7C967.2 1142.7 966.9 1142.6 959.0 1144.8C955.4 1145.9 944.0 1149.2 933.5 1152.3C923.0 1155.3 908.4 1159.5 901.0 1161.4C893.6 1163.4 883.7 1166.2 879.0 1167.6C869.4 1170.5 824.2 1182.0 822.5 1182.0C821.9 1182.0 820.9 1181.5 820.2 1180.8Z"/>
        </svg>
        <div class="brand-text">
          <h1>Debate<span>AI</span></h1>
          <p>AOSSIE • Open Source Intellectual Arena</p>
        </div>
      </div>
      <div class="report-title-badge">
        <h2>Performance Report</h2>
        <span class="stamp">Official Transcript & Scorecard</span>
      </div>
    </div>

    <!-- Metadata Card -->
    <div class="metadata-card page-break-avoid">
      <div class="meta-item">
        <strong>Debate Motion / Topic</strong>
        <span>${escapeHtml(data.topic)}</span>
      </div>
      <div class="meta-item">
        <strong>Session Date</strong>
        <span>${escapeHtml(formattedDate)}</span>
      </div>
      <div class="meta-item">
        <strong>Match Category</strong>
        <span>${escapeHtml(data.matchType)}</span>
      </div>
      <div class="meta-item">
        <strong>Evaluation Model</strong>
        <span>DebateAI Multi-Agent Judge</span>
      </div>
    </div>

    <!-- Participants Grid -->
    <div class="participants-grid page-break-avoid">
      <!-- Player 1 -->
      <div class="player-card ${p1Won ? 'winner' : ''}">
        <div class="player-header">
          <div>
            <div class="player-name">${escapeHtml(data.player1.name)}</div>
            ${p1Won ? '<div class="winner-ribbon">🏆 Debate Winner</div>' : ''}
          </div>
          <span class="player-stance-tag ${
            data.player1.stance.toLowerCase().includes('for')
              ? 'stance-for'
              : 'stance-against'
          }">
            ${escapeHtml(data.player1.stance)}
          </span>
        </div>
        <div class="player-score-box">
          <span class="player-score-num">${escapeHtml(
            String(data.player1.totalScore)
          )}</span>
          <span class="player-score-max">points</span>
        </div>
        ${
          data.player1.ratingImpact
            ? `<div style="font-size: 11px; margin-top: 4px; color: #64748b;">Rating: ${escapeHtml(
                data.player1.ratingImpact
              )}</div>`
            : ''
        }
      </div>

      <!-- Player 2 -->
      <div class="player-card ${p2Won ? 'winner' : ''}">
        <div class="player-header">
          <div>
            <div class="player-name">${escapeHtml(data.player2.name)}</div>
            ${p2Won ? '<div class="winner-ribbon">🏆 Debate Winner</div>' : ''}
          </div>
          <span class="player-stance-tag ${
            data.player2.stance.toLowerCase().includes('for')
              ? 'stance-for'
              : 'stance-against'
          }">
            ${escapeHtml(data.player2.stance)}
          </span>
        </div>
        <div class="player-score-box">
          <span class="player-score-num">${escapeHtml(
            String(data.player2.totalScore)
          )}</span>
          <span class="player-score-max">points</span>
        </div>
        ${
          data.player2.ratingImpact
            ? `<div style="font-size: 11px; margin-top: 4px; color: #64748b;">Rating: ${escapeHtml(
                data.player2.ratingImpact
              )}</div>`
            : ''
        }
      </div>
    </div>

    <!-- Scorecard Section -->
    <div class="page-break-avoid">
      <div class="section-title">📊 Detailed Round Scorecard</div>
      <table class="scorecard-table">
        <thead>
          <tr>
            <th>Round</th>
            <th>${escapeHtml(data.player1.name)} (${escapeHtml(
              data.player1.stance
            )})</th>
            <th>${escapeHtml(data.player2.name)} (${escapeHtml(
              data.player2.stance
            )})</th>
          </tr>
        </thead>
        <tbody>
          ${scorecardRowsHtml}
        </tbody>
        <tfoot>
          <tr>
            <td>TOTAL SCORE</td>
            <td><strong>${escapeHtml(
              String(data.player1.totalScore)
            )} pts</strong></td>
            <td><strong>${escapeHtml(
              String(data.player2.totalScore)
            )} pts</strong></td>
          </tr>
        </tfoot>
      </table>
    </div>

    <!-- Verdict Box -->
    <div class="verdict-box page-break-avoid">
      <div class="verdict-header">
        <span class="verdict-badge">⚖️ Official Verdict: ${escapeHtml(
          data.verdict.winner
        )} Wins!</span>
      </div>
      ${
        data.verdict.congratulations
          ? `<div class="verdict-congrats">${escapeHtml(
              data.verdict.congratulations
            )}</div>`
          : ''
      }
      <div class="verdict-reason">${escapeHtml(data.verdict.reason)}</div>
    </div>

    <!-- Coach Improvement Skills -->
    ${
      coachSkillsHtml
        ? `
      <div class="coach-section page-break-avoid">
        <div class="section-title">🎓 Skills to Improve (Debate Coach Recommendations)</div>
        <div class="coach-grid">
          ${coachSkillsHtml}
        </div>
      </div>
    `
        : ''
    }

    <!-- Complete Transcript -->
    <div class="transcript-section">
      <div class="section-title">💬 Debate Dialogue & Arguments Transcript</div>
      ${messagesHtml}
    </div>

    <!-- Verification Footer -->
    <div class="footer-section page-break-avoid">
      <p><strong>Verified Debate Record</strong> • Generated by DebateAI Analytics Platform</p>
      <p>DebateAI is an open-source initiative under the Australian Open Source Software Innovation and Education (AOSSIE).</p>
      <p>Suitable for debate society submissions, academic archives, and intellectual portfolios.</p>
    </div>
  </div>
</body>
</html>`;
}

/**
 * Downloads / Prints the Debate Performance Report as PDF
 */
export function downloadDebateReportPdf(data: DebateReportData): void {
  const htmlContent = generateDebateReportHtml(data);
  const safeTopic = data.topic.replace(/[^a-zA-Z0-9_-]/g, '_').substring(0, 35);
  const reportTitle = `DebateAI_Report_${safeTopic || 'Debate'}`;

  // Try opening dedicated printable window
  const printWindow = window.open('', '_blank');
  if (printWindow) {
    printWindow.document.title = reportTitle;
    printWindow.document.open();
    printWindow.document.write(htmlContent);
    printWindow.document.close();
    return;
  }

  // Fallback to hidden iframe if popups are completely restricted
  const iframe = document.createElement('iframe');
  iframe.style.position = 'fixed';
  iframe.style.right = '0';
  iframe.style.bottom = '0';
  iframe.style.width = '0';
  iframe.style.height = '0';
  iframe.style.border = '0';
  document.body.appendChild(iframe);

  const doc = iframe.contentWindow?.document;
  if (doc) {
    doc.open();
    doc.write(htmlContent);
    doc.close();
    iframe.contentWindow?.focus();
    iframe.contentWindow?.print();
  }

  setTimeout(() => {
    if (document.body.contains(iframe)) {
      document.body.removeChild(iframe);
    }
  }, 60000);
}
