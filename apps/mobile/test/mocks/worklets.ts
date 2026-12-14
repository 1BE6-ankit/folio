export const scheduleOnRN = <A extends unknown[]>(fn: (...a: A) => void, ...args: A) => fn(...args);
export const scheduleOnUI = scheduleOnRN;
