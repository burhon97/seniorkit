import AsyncStorage from '@react-native-async-storage/async-storage';

export async function saveSession(token: string) {
  await AsyncStorage.setItem('auth_token', token);
  console.log('saved session', token);
}

export function newNonce() {
  const nonce = Math.random().toString(36).slice(2);
  return nonce;
}
