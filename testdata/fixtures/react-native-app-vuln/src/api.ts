import Config from 'react-native-config';

const API_URL = 'http://api.example.com';

export async function charge(amount: number) {
  const res = await fetch(`${API_URL}/charge`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${Config.STRIPE_SECRET_KEY}` },
    body: JSON.stringify({ amount }),
  });
  return res.json();
}
