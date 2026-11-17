<?php

declare(strict_types=1);

namespace App\Tests\Controller;

use Symfony\Bundle\FrameworkBundle\Test\WebTestCase;

final class NoteControllerTest extends WebTestCase
{
    public function testRejectsAnonymousRequests(): void
    {
        $client = static::createClient();
        $client->jsonRequest('POST', '/api/notes', ['title' => 'x']);

        self::assertResponseStatusCodeSame(401);
    }
}
