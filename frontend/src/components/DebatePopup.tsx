import config from "../config/config";
import React, { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { X } from 'lucide-react';
import RoomBrowser from './RoomBrowser';
import Matchmaking from './Matchmaking';
import { Button } from './ui/button';

interface DebatePopupProps {
  onClose: () => void;
}

const baseURL = config.baseUrl || 'http://localhost:1313';

interface ActiveRoom {
  id: string;
  canClose: boolean;
}

const DebatePopup: React.FC<DebatePopupProps> = ({ onClose }) => {
  const navigate = useNavigate();
  const [roomCode, setRoomCode] = useState('');
  const [activeRoom, setActiveRoom] = useState<ActiveRoom | null>(null);
  const [recoveryError, setRecoveryError] = useState('');
  const [activeTab, setActiveTab] = useState<'create' | 'join' | 'matchmaking'>(
    'create'
  );

  useEffect(() => {
    const token = localStorage.getItem('token');
    if (!token) return;

    fetch(`${baseURL}/rooms/my-active`, {
      headers: { Authorization: `Bearer ${token}` },
    })
      .then(async (response) => {
        if (response.status === 404) return;
        if (!response.ok) throw new Error('Unable to find unfinished room');
        setActiveRoom(await response.json());
      })
      .catch(() => setRecoveryError('Unable to check for an unfinished debate.'));
  }, []);

  const handleCloseActiveRoom = async () => {
    if (!activeRoom) return;
    const token = localStorage.getItem('token');
    try {
      const closeResponse = await fetch(`${baseURL}/rooms/${activeRoom.id}/close`, {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}` },
      });
      if (!closeResponse.ok) {
        const data = await closeResponse.json().catch(() => null);
        setRecoveryError(data?.error || 'Unable to close the unfinished debate.');
        return;
      }
      setActiveRoom(null);
      setRecoveryError('');
    } catch {
      setRecoveryError('Unable to close the unfinished debate.');
    }
  };

  // Handler to join a debate room by sending the room code via navigation.
  const handleJoinRoom = async () => {
    const trimmedRoomCode = roomCode.trim();
    if (!trimmedRoomCode) return;

    const token = localStorage.getItem('token');
    if (!token) {
      alert('Please sign in again.');
      return;
    }

    try {
      const response = await fetch(
        `${baseURL}/rooms/${encodeURIComponent(trimmedRoomCode)}/join`,
        {
          method: 'POST',
          headers: {
            Authorization: `Bearer ${token}`,
          },
        }
      );

      if (!response.ok) {
        const data = await response.json().catch(() => null);
        alert(data?.error || 'Unable to join this room.');
        return;
      }

      navigate(`/debate-room/${trimmedRoomCode}`);
      onClose();
    } catch {
      alert('Unable to connect to the server.');
    }
  };

  // Handler to create a new room by sending a POST request to the backend.
  const handleCreateRoom = async () => {
    const token = localStorage.getItem('token');
    try {
      // Sending a POST request to create a new room.
      // You might also send additional parameters (e.g., room type, settings).
      const response = await fetch(`${baseURL}/rooms`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        // Here we send an example payload with the room type.
        body: JSON.stringify({ type: 'public' }),
      });
      if (!response.ok) {
        alert('Error creating room.');
        return;
      }
      const room = await response.json();
      navigate(`/debate-room/${room.id}`);
      onClose();
    } catch {
      alert('Error creating room.');
    }
  };

  return (
    <div className='fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center'>
      {/* Modal Card with a max-height so that it does not exceed the viewport */}
      <div className='relative bg-card text-foreground p-6 rounded-lg shadow-lg w-[42rem] flex flex-col max-h-[100vh]'>
        <button
          onClick={onClose}
          className='absolute top-3 right-3 text-muted-foreground hover:text-foreground'
        >
          <X size={20} />
        </button>

        {activeRoom && (
          <div className='mb-4 rounded-lg border border-border bg-muted/40 p-4' role='status'>
            <p className='font-semibold'>Unfinished debate</p>
            <p className='mt-1 text-sm text-muted-foreground'>Room code: {activeRoom.id}</p>
            {activeRoom.canClose ? (
              <div className='mt-3 flex flex-col items-start gap-1'>
                <Button variant='link' className='h-auto px-0 py-1' onClick={handleCloseActiveRoom}>
                  Close the last room
                </Button>
                <Button asChild variant='link' className='h-auto px-0 py-1'>
                  <Link to={`/debate-room/${encodeURIComponent(activeRoom.id)}`} onClick={onClose}>
                    Continue the debate
                  </Link>
                </Button>
              </div>
            ) : (
              <div className='mt-3 flex flex-col items-start gap-1'>
                <p className='text-sm text-muted-foreground'>
                  Ask the room creator to close it before starting another.
                </p>
                <Button asChild variant='link' className='h-auto px-0 py-1'>
                  <Link to={`/debate-room/${encodeURIComponent(activeRoom.id)}`} onClick={onClose}>
                    Continue the debate
                  </Link>
                </Button>
              </div>
            )}
          </div>
        )}
        {recoveryError && (
          <p role='alert' className='mb-4 text-sm text-destructive'>
            {recoveryError}
          </p>
        )}

        {/* Tab Navigation */}
        <div className='flex mb-6 border-b border-border'>
          <button
            onClick={() => setActiveTab('create')}
            className={`px-4 py-2 font-medium transition ${
              activeTab === 'create'
                ? 'text-primary border-b-2 border-primary'
                : 'text-muted-foreground hover:text-foreground'
            }`}
          >
            Create Room
          </button>
          <button
            onClick={() => setActiveTab('join')}
            className={`px-4 py-2 font-medium transition ${
              activeTab === 'join'
                ? 'text-primary border-b-2 border-primary'
                : 'text-muted-foreground hover:text-foreground'
            }`}
          >
            Join Room
          </button>
          <button
            onClick={() => setActiveTab('matchmaking')}
            className={`px-4 py-2 font-medium transition ${
              activeTab === 'matchmaking'
                ? 'text-primary border-b-2 border-primary'
                : 'text-muted-foreground hover:text-foreground'
            }`}
          >
            🎯 Matchmaking
          </button>
        </div>

        {/* Tab Content */}
        {activeTab === 'create' && (
          <div className='flex flex-col items-center'>
            <h2 className='text-xl font-semibold mb-3'>Create a Debate</h2>
            <p className='text-muted-foreground text-sm text-center mb-6'>
              Start a new debate and invite others with a unique room code.
            </p>
            <button
              onClick={handleCreateRoom}
              className='bg-primary text-primary-foreground px-6 py-3 rounded-lg hover:bg-primary/90 transition w-full'
            >
              Create Room
            </button>
          </div>
        )}

        {activeTab === 'join' && (
          <div className='flex flex-col items-center'>
            <h2 className='text-xl font-semibold mb-3'>Join a Debate</h2>
            <p className='text-muted-foreground text-sm text-center mb-6'>
              Enter a room code to join an ongoing debate.
            </p>
            <input
              type='text'
              value={roomCode}
              onChange={(e) => setRoomCode(e.target.value)}
              placeholder='Enter Room Code'
              className='w-full p-3 border border-border rounded-lg text-center bg-input text-foreground mb-4'
            />
            <button
              onClick={handleJoinRoom}
              className='bg-primary text-primary-foreground px-6 py-3 rounded-lg hover:bg-primary/90 transition w-full'
            >
              Join Room
            </button>
          </div>
        )}

        {activeTab === 'matchmaking' && (
          <div className='flex flex-col'>
            <h2 className='text-xl font-semibold mb-3 text-center'>
              Smart Matchmaking
            </h2>
            <p className='text-muted-foreground text-sm text-center mb-6'>
              Get automatically matched with opponents of similar skill level.
            </p>
            <div
              className='overflow-y-auto'
              style={{ maxHeight: 'calc(100vh - 400px)' }}
            >
              <Matchmaking />
            </div>
          </div>
        )}

        {/* RoomBrowser - only show when not in matchmaking tab */}
        {activeTab !== 'matchmaking' && (
          <div
            className='mt-8 overflow-y-auto'
            style={{ maxHeight: 'calc(100vh - 300px)' }}
          >
            <RoomBrowser />
          </div>
        )}
      </div>
    </div>
  );
};

export default DebatePopup;
