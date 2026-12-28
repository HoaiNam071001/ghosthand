// Cờ bật / tắt nhớ trên máy (localStorage) – mặc định tắt. Dùng cho các thanh thu gọn / mở.
import { useState } from 'react';

export function usePersistedFlag(key: string): [boolean, () => void] {
  const [on, setOn] = useState(() => {
    try {
      return localStorage.getItem(key) === '1';
    } catch {
      return false;
    }
  });
  const toggle = () => {
    try {
      localStorage.setItem(key, on ? '0' : '1');
    } catch {
      // không lưu được thì chỉ giữ trong phiên
    }
    setOn(!on);
  };
  return [on, toggle];
}
