import { request } from './client';
import type {
  AuthResponse,
  Goal,
  GoalInput,
  GoalPatch,
  GoalStatus,
  Habit,
  HabitInput,
  HabitLog,
  HabitPatch,
  HabitStats,
  Insights,
  IsoDate,
  PublicUser,
} from './types';

/**
 * One function per endpoint. Every call that computes stats or progress sends
 * the user's local `today`, because that is the only definition of a day that
 * makes a streak mean what the user thinks it means.
 */

export const authApi = {
  register: (body: { email: string; password: string; displayName?: string | null }) =>
    request<AuthResponse>('POST', '/auth/register', { body }),
  login: (body: { email: string; password: string }) =>
    request<AuthResponse>('POST', '/auth/login', { body }),
  me: () => request<PublicUser>('GET', '/auth/me'),
  updateProfile: (body: { displayName: string | null }) => request<PublicUser>('PATCH', '/me', { body }),
  /** Revokes every other session; the response carries this device's fresh token. */
  changePassword: (body: { currentPassword: string; newPassword: string }) =>
    request<AuthResponse>('PUT', '/me/password', { body }),
  revokeSessions: () => request<AuthResponse>('POST', '/me/sessions/revoke'),
  /** Tells the server this device's timezone and language, for reminders. */
  updateDevice: (body: { timezone: string; locale: string }) => request<PublicUser>('PUT', '/me/device', { body }),
  deleteAccount: (password: string) => request<void>('DELETE', '/me', { body: { password } }),
};

export const habitsApi = {
  list: (date: IsoDate, includeArchived = false) =>
    request<{ habits: Habit[] }>('GET', '/habits', { query: { date, includeArchived } }).then((r) => r.habits),
  get: (id: number, date: IsoDate) => request<Habit>('GET', `/habits/${id}`, { query: { date } }),
  create: (body: HabitInput, date: IsoDate) => request<Habit>('POST', '/habits', { body, query: { date } }),
  update: (id: number, body: HabitPatch, date: IsoDate) =>
    request<Habit>('PATCH', `/habits/${id}`, { body, query: { date } }),
  remove: (id: number) => request<void>('DELETE', `/habits/${id}`),

  logs: (id: number, from: IsoDate, to: IsoDate) =>
    request<{ logs: HabitLog[] }>('GET', `/habits/${id}/logs`, { query: { from, to } }).then((r) => r.logs),
  /** `amount` is the day's total for a measurable habit, never an increment. */
  mark: (id: number, day: IsoDate, today: IsoDate, extra: { note?: string | null; amount?: number } = {}) =>
    request<{ log: HabitLog; stats: HabitStats }>('PUT', `/habits/${id}/logs/${day}`, {
      body: extra.note || extra.amount !== undefined ? { note: extra.note || undefined, amount: extra.amount } : undefined,
      query: { date: today },
    }),
  unmark: (id: number, day: IsoDate, today: IsoDate) =>
    request<{ stats: HabitStats }>('DELETE', `/habits/${id}/logs/${day}`, { query: { date: today } }),
};

export const goalsApi = {
  list: (date: IsoDate, status?: GoalStatus) =>
    request<{ goals: Goal[] }>('GET', '/goals', { query: { date, status } }).then((r) => r.goals),
  create: (body: GoalInput, date: IsoDate) => request<Goal>('POST', '/goals', { body, query: { date } }),
  update: (id: number, body: GoalPatch, date: IsoDate) =>
    request<Goal>('PATCH', `/goals/${id}`, { body, query: { date } }),
  remove: (id: number) => request<void>('DELETE', `/goals/${id}`),
};

export const pushApi = {
  publicKey: () => request<{ publicKey: string }>('GET', '/push/public-key').then((r) => r.publicKey),
  subscribe: (subscription: PushSubscriptionJSON) => request<void>('POST', '/push/subscriptions', { body: subscription }),
  unsubscribe: (endpoint: string) => request<void>('DELETE', '/push/subscriptions', { body: { endpoint } }),
  test: () => request<{ delivered: number }>('POST', '/push/test'),
};

export const insightsApi = {
  get: (date: IsoDate, days: number) => request<Insights>('GET', '/insights', { query: { date, days } }),
};
