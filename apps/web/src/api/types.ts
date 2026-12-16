/**
 * The HTTP contract with apps/api. Mirrors internal/transport/httpapi/dto.go
 * and docs/04-api-contract.md — change all three together.
 */

export type HabitType = 'build' | 'break';
/** `partial`: a measurable habit's day below target — shown, but not a done day. */
export type LogStatus = 'completed' | 'relapsed' | 'partial';

/** A measurable habit's daily target, e.g. 2000 "ml". */
export interface Target {
  amount: number;
  unit: string;
}
export type GoalStatus = 'active' | 'achieved' | 'abandoned';

/** A calendar day, `YYYY-MM-DD`, always in the user's local timezone. */
export type IsoDate = string;

export interface PublicUser {
  id: number;
  email: string;
  displayName: string | null;
  /** IANA zone and language the device last reported; reminders use both. */
  timezone: string;
  locale: string;
  createdAt: string;
}

export interface AuthResponse {
  token: string;
  expiresAt: string;
  user: PublicUser;
}

export interface HabitStats {
  /** Consecutive completed days (build) or clean days since the last relapse (break). */
  currentStreak: number;
  longestStreak: number;
  /** Completed (build) or clean (break) days in the trailing window. */
  weeklyCompletedDays: number;
  weeklyMissedDays: number;
  weeklyCompletionRate: number;
  /** 7 once the habit is a week old, its lifetime before that. Render this, never a literal 7. */
  weeklyWindowDays: number;
  lastRelapseDate: IsoDate | null;
  /** "weeks" for a weekly habit; streaks and goal targets are counted in it. */
  streakUnit: StreakUnit;
  /** Part of today's plan: false on a day off, or once a weekly target is met. */
  scheduledToday: boolean;
}

export type StreakUnit = 'days' | 'weeks';

export type ScheduleKind = 'daily' | 'weekdays' | 'weekly';

/** Which days a build habit is expected on. Weekdays: Monday = 0. */
export interface Schedule {
  kind: ScheduleKind;
  days: number[];
  perWeek: number | null;
}

export interface HabitLog {
  id: number;
  habitId: number;
  date: IsoDate;
  status: LogStatus;
  note: string | null;
  /** The day's total for a measurable habit. */
  amount: number | null;
}

export interface Habit {
  id: number;
  name: string;
  type: HabitType;
  description: string | null;
  color: string | null;
  icon: string | null;
  createdOn: IsoDate;
  /** Daily reminder, "HH:MM" local time, or null. */
  reminderTime: string | null;
  schedule: Schedule;
  /** Null for a plain check-in habit. */
  target: Target | null;
  archivedAt: string | null;
  createdAt: string;
  todayLog: HabitLog | null;
  stats: HabitStats;
}

export interface Goal {
  id: number;
  habitId: number;
  habitName: string;
  habitType: HabitType;
  title: string;
  description: string | null;
  targetDays: number | null;
  targetDate: IsoDate | null;
  status: GoalStatus;
  /** The linked habit's current streak. */
  progressDays: number;
  /** 1 once achieved, even after the streak has since ended. */
  progressRate: number | null;
  /** First day the target was reached since the goal was set; derived from history. */
  achievedOn: IsoDate | null;
  /** The habit's streak unit; targetDays and progressDays are counted in it. */
  streakUnit: StreakUnit;
  createdOn: IsoDate;
  createdAt: string;
}

export interface InsightDay {
  date: IsoDate;
  tracked: number;
  done: number;
  rate: number;
}

export interface HabitInsight {
  habitId: number;
  name: string;
  type: HabitType;
  color: string | null;
  icon: string | null;
  /** "weeks" for a weekly habit, whose tracked/done figures then count weeks. */
  unit: StreakUnit;
  trackedDays: number;
  doneDays: number;
  rate: number;
  currentStreak: number;
  longestStreak: number;
}

export interface Insights {
  from: IsoDate;
  to: IsoDate;
  overallRate: number;
  perfectDays: number;
  totalDone: number;
  activeHabits: number;
  bestStreak: number;
  bestStreakFor: string | null;
  days: InsightDay[];
  habits: HabitInsight[];
}

export interface ApiErrorBody {
  error: { code: string; message: string; fields?: Record<string, string> };
}

export interface HabitInput {
  name: string;
  type: HabitType;
  description: string | null;
  color: string | null;
  icon: string | null;
  reminderTime: string | null;
  schedule: Schedule;
  target: Target | null;
}

export type HabitPatch = Partial<Omit<HabitInput, 'type'>> & { archived?: boolean };

export interface GoalInput {
  habitId: number;
  title: string;
  description: string | null;
  targetDays: number | null;
  targetDate: IsoDate | null;
}

/** `achieved` is reached, never set: only active/abandoned are accepted. */
export type GoalPatch = Partial<Omit<GoalInput, 'habitId'>> & { status?: Exclude<GoalStatus, 'achieved'> };
