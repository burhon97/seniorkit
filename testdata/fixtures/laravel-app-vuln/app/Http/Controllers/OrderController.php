<?php

namespace App\Http\Controllers;

use App\Models\Order;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;

class OrderController extends Controller
{
    public function search(Request $request)
    {
        $q = $request->input('q');
        return DB::select("select * from orders where customer = '$q'");
    }

    public function store(Request $request)
    {
        return Order::create($request->all());
    }

    public function export(Request $request)
    {
        $name = $request->input('file');
        exec('zip /tmp/export.zip ' . $name);
        return response()->download('/tmp/export.zip');
    }

    public function calc(Request $request)
    {
        return eval('return ' . $request->input('expr') . ';');
    }

    public function restore(Request $request)
    {
        $cart = unserialize($request->cookie('cart'));
        return response()->json($cart);
    }

    public function back(Request $request)
    {
        return redirect($request->input('next'));
    }

    public function upload(Request $request)
    {
        $file = $request->file('doc');
        $file->storeAs('uploads', $file->getClientOriginalName());
        return back();
    }

    public function token()
    {
        $token = md5(mt_rand());
        $resetToken = substr(str_shuffle('abcdef0123456789'), 0, 16);
        return [$token, $resetToken];
    }

    public function webhook(Request $request)
    {
        $signature = $request->header('X-Signature');
        if ($signature == hash_hmac('sha256', $request->getContent(), env('WEBHOOK_SECRET'))) {
            return 'ok';
        }
        try {
            DB::table('logs')->insert(['at' => now()]);
        } catch (\Exception $e) {}
        return 'no';
    }

    public function fetch()
    {
        $ch = curl_init('https://partner.example.com/feed');
        curl_setopt($ch, CURLOPT_SSL_VERIFYPEER, false);
        $body = @curl_exec($ch);
        dd($body);
    }

    public function login(Request $request)
    {
        $user = DB::table('users')->where('email', $request->input('email'))->first();
        return $user && $user->password === md5($request->input('password'));
    }
}
