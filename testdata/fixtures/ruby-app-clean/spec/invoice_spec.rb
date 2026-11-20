# frozen_string_literal: true

RSpec.describe Invoice do
  it "sums lines in cents" do
    lines = [Invoice::Line.new(description: "Seat", unit_cents: 1250, quantity: 3)]
    expect(described_class.new(lines).total_cents).to eq(3750)
  end

  it "rejects an empty invoice" do
    expect { described_class.new([]) }.to raise_error(ArgumentError)
  end
end
