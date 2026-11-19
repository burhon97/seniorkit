<?php

declare(strict_types=1);

namespace App\Controller;

use App\Dto\CreateNote;
use App\Entity\Note;
use Doctrine\ORM\EntityManagerInterface;
use Symfony\Bundle\FrameworkBundle\Controller\AbstractController;
use Symfony\Component\HttpFoundation\JsonResponse;
use Symfony\Component\HttpKernel\Attribute\MapRequestPayload;
use Symfony\Component\Routing\Attribute\Route;
use Symfony\Component\Security\Http\Attribute\IsGranted;

#[IsGranted('ROLE_USER')]
final class NoteController extends AbstractController
{
    #[Route('/api/notes', methods: ['POST'])]
    public function create(#[MapRequestPayload] CreateNote $input, EntityManagerInterface $em): JsonResponse
    {
        $note = new Note($input->title);
        $em->persist($note);
        $em->flush();

        return $this->json(['id' => $note->id, 'title' => $note->title], 201);
    }
}
