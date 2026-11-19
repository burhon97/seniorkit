#!/usr/bin/env bats

@test "rejects an unknown environment" {
  run scripts/deploy.sh nowhere
  [ "$status" -eq 2 ]
  [[ $output == *usage* ]]
}
