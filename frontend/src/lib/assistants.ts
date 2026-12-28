import type { ApiTokenItem } from './types';

export const MAX_API_TOKENS = 5;
/** Days a token can last; the server accepts no other values. */
export const TOKEN_LIFETIMES = [30, 90, 365] as const;
export type TokenLifetime = (typeof TOKEN_LIFETIMES)[number];
export const DEFAULT_TOKEN_LIFETIME: TokenLifetime = 90;

/** What the connection is called inside the assistant. */
const CONNECTION_NAME = 'money';
export const CLAUDE_CONNECTORS_URL = 'https://claude.ai/customize/connectors';

export const ASSISTANT_IDS = ['claude', 'claudeCode', 'chatgpt', 'gemini'] as const;
export type AssistantId = (typeof ASSISTANT_IDS)[number];

/** `text`, `label` and `note` are translation keys. */
interface ConnectStep {
  text: string;
  /** Text to paste in this step; it may contain the token. */
  copy?: { label: string; value: string };
  link?: { label: string; href: string };
}

export interface ConnectGuide {
  name: string;
  note?: string;
  steps: ConnectStep[];
}

/** The address people enter in their assistant. */
export function assistantAddress(origin: string): string {
  return `${origin}/mcp`;
}

/** The steps for each assistant, with everything to paste already filled in. */
export function connectGuides(origin: string, token: string): Record<AssistantId, ConnectGuide> {
  const address = assistantAddress(origin);
  const bearer = `Bearer ${token}`;
  const header = `"Authorization: ${bearer}"`;
  const ask: ConnectStep = { text: 'assistants.stepAsk' };

  return {
    claude: {
      name: 'Claude',
      steps: [
        { text: 'assistants.claudeOpen', link: { label: 'assistants.claudeLink', href: CLAUDE_CONNECTORS_URL } },
        { text: 'assistants.claudeAddress', copy: { label: 'assistants.addressLabel', value: address } },
        { text: 'assistants.claudeToken', copy: { label: 'assistants.tokenLabel', value: token } },
        { text: 'assistants.claudeHeader', copy: { label: 'assistants.headerLabel', value: bearer } },
        ask,
      ],
    },
    claudeCode: {
      name: 'Claude Code',
      steps: [
        {
          text: 'assistants.stepCommand',
          copy: {
            label: 'assistants.commandLabel',
            value: `claude mcp add --scope user --transport http ${CONNECTION_NAME} ${address} --header ${header}`,
          },
        },
        { text: 'assistants.claudeCodeCheck' },
        ask,
      ],
    },
    chatgpt: {
      name: 'ChatGPT',
      note: 'assistants.chatgptNote',
      steps: [
        { text: 'assistants.chatgptOpen' },
        {
          text: 'assistants.chatgptPaste',
          copy: {
            label: 'assistants.settingsLabel',
            value: [
              `[mcp_servers.${CONNECTION_NAME}]`,
              `url = "${address}"`,
              `http_headers = { "Authorization" = "${bearer}" }`,
            ].join('\n'),
          },
        },
        { text: 'assistants.chatgptRestart' },
        ask,
      ],
    },
    gemini: {
      name: 'Gemini',
      note: 'assistants.geminiNote',
      steps: [
        {
          text: 'assistants.stepCommand',
          copy: {
            label: 'assistants.commandLabel',
            value: `agy mcp add --type http -H ${header} ${CONNECTION_NAME} ${address}`,
          },
        },
        { text: 'assistants.geminiCheck' },
        ask,
      ],
    },
  };
}

/** Hides the token in text shown on screen, so that a screenshot does not give it away. */
export function maskToken(text: string, token: string): string {
  return text.replaceAll(token, 'lmm_••••••••');
}

export function isExpired(token: Pick<ApiTokenItem, 'expires_at'>, now = Date.now()): boolean {
  return Date.parse(token.expires_at) <= now;
}
