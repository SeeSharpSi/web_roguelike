export interface Position {
  x: number;
  y: number;
  coordinate: string;
}

export interface ItemInfo {
  type: string;
  name: string;
  description: string;
  count?: number;
  uses?: number;
  power?: number;
  loaded?: number;
  capacity?: number;
}

export interface RoleInfo {
  kind: string;
  label: string;
  objective: string;
  target_seat?: number;
}

export interface WallInfo {
  type: string;
  health?: number;
  passable: boolean;
  door: boolean;
  destructible: boolean;
  open: boolean;
  broken: boolean;
}

export interface ArmedChargeInfo {
  position: Position;
  direction: string;
  damage: number;
  explodes_round: number;
  owner_seat?: number;
}

export interface IntruderInfo {
  id: string;
  type: string;
  health: number;
  strength: number;
  position: Position;
  disguise_seat?: number;
  has_keycard?: boolean;
  keycard_uses?: number;
}

export interface LegalActionRequest {
  action?: string;
  direction?: string;
  item?: string;
  weapon?: string;
  distance?: number;
  count?: number;
  target_kind?: string;
  target_id?: string;
}

export interface LegalAction {
  id: string;
  kind: string;
  label: string;
  request: LegalActionRequest;
}

export interface HostAction {
  id: string;
  label: string;
}

export interface CrewMember {
  seat: number;
  username: string;
  character_name: string;
  alive: boolean;
  health: number;
  position: Position;
  locked: boolean;
  is_host: boolean;
  is_viewer: boolean;
}

export interface ResultInfo {
  seat: number;
  username: string;
  character_name: string;
  alive: boolean;
  role: RoleInfo;
  objective_complete: boolean;
  winner: boolean;
}

export interface Observation {
  schema_version: number;
  room: {
    code: string;
    status: string;
    round: number;
    max_rounds: number;
    revision: number;
    host_seat: number;
    charted_rooms: number;
    total_rooms: number;
    width: number;
    length: number;
    end_reason?: string;
    log: string[];
  };
  viewer: {
    seat: number;
    username: string;
    character_name: string;
    alive: boolean;
    health: number;
    stamina: number;
    strength: number;
    position: Position;
    locked: boolean;
    is_host: boolean;
    role?: RoleInfo;
    inventory: ItemInfo[];
    found_keycard: boolean;
    intruders_killed: number;
    last_action_outcome?: string;
    last_action_round?: number;
    legal_actions: LegalAction[];
  };
  crew: CrewMember[];
  current_room: {
    position: Position;
    walls: {
      north: WallInfo;
      south: WallInfo;
      east: WallInfo;
      west: WallInfo;
    };
    items: ItemInfo[];
    noise: number;
    intruders: IntruderInfo[];
  };
  visible_intruders: IntruderInfo[];
  visible_noise: Array<{ position: Position; amount: number }>;
  legal_actions: LegalAction[];
  host_actions: HostAction[];
  armed_charges: ArmedChargeInfo[];
  results?: ResultInfo[];
}

export interface AgentActionChoice {
  action_id: string;
  reason: string;
}

export interface AgentHistoryEntry {
  round: number;
  lock_round: number;
  action_id: string;
  label: string;
  reason: string;
  submitted: boolean;
  outcome?: string;
}

export interface AgentBug {
  title: string;
  severity: "low" | "medium" | "high";
  area: string;
  round: number | null;
  expected: string;
  actual: string;
  repro: string;
  confidence: "low" | "medium" | "high";
}

export interface AgentReport {
  summary: string;
  bugs: AgentBug[];
  confusions: string[];
  suggestions: string[];
}

export interface HarnessAnomaly {
  kind: string;
  message: string;
  round?: number;
  seat?: number;
  details?: string;
}

export interface ActionTimelineEntry {
  step: number;
  start_round: number;
  seat: number;
  username: string;
  action_id: string;
  label: string;
  reason: string;
  request?: LegalActionRequest;
  response_status?: number;
  response_error?: string;
}

export interface AgentReportRecord {
  seat: number;
  username: string;
  character_name: string;
  report: AgentReport | null;
  error?: string;
  raw_response?: string;
}

export interface PlaytestReport {
  schema_version: number;
  timestamp_utc: string;
  seed: string;
  commit: string;
  base_url: string;
  llm_base_url: string;
  model: string;
  reasoning_effort?: string;
  players: number;
  duration_ms: number;
  final_status: string;
  end_reason: string;
  rounds_played: number;
  winners: string[];
  results: ResultInfo[];
  timeline: ActionTimelineEntry[];
  anomalies: HarnessAnomaly[];
  agents: AgentReportRecord[];
}

export interface PlaytestOptions {
  baseUrl: string;
  seed: string;
  commit: string;
  reportDir: string;
  players: number;
  maxTurns: number;
  agentRetries: number;
  agentTimeoutMs: number;
  agentConcurrency: number;
  temperature: number;
  maxTokens: number;
  reportMaxTokens: number;
  model: string;
  reasoningEffort?: string;
  llmBaseUrl: string;
  apiKey?: string;
  llmRetries: number;
  verbose: boolean;
}
