import en from './en.json';
import zhCN from './zh-CN.json';
import { get } from 'svelte/store';
import { session } from '../stores/session.js';

const dictionaries = {
  en,
  'zh-CN': zhCN
};

export function t(key) {
  const locale = get(session).locale || 'en';
  const dictionary = dictionaries[locale] || dictionaries.en;
  return key.split('.').reduce((value, part) => value?.[part], dictionary) || key;
}
